import { TestBed } from '@angular/core/testing';
import type { Timestamp } from '@bufbuild/protobuf/wkt';
import { vi } from 'vitest';

import {
  CombatantKind,
  type Encounter,
  ReactionKind,
  type ReactionWindow,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { MasterAutoPass } from './auto-pass';
import { fakeCombatClient } from './combat-client-testing';
import { CombatState } from './combat-state';
import { combatant, encounter, reactionWindow } from './combat-testing';

// The clock of the automatic pass is the server's (`opened_at`, `open_ms`): these are the measures of the evening repairs, item 9.

const ID = '0f1e2d3c-4b5a-4987-a6b5-c4d3e2f1a0b9';
const at = (iso: string, nanos = 0): Timestamp =>
  ({ seconds: BigInt(Date.parse(iso) / 1000), nanos }) as Timestamp;
/** 2026-12-25T10:00:00.123999Z and 10:00:30.124Z, with the keys both sides derive from them. */
const FIRST = at('2026-12-25T10:00:00Z', 123_999_000);
const FIRST_KEY = 'f0e1d2c3-b4a5-4678-a94a-3a8eb1aafe3d';
const SECOND = at('2026-12-25T10:00:30Z', 124_000_000);
const SECOND_KEY = 'f0e1d2c3-b4a5-4678-a94a-3a8eb1ab49ea';

const toren = combatant({ id: 't', label: 'Toren', kind: CombatantKind.PLAYER, mine: true });
const goblin = combatant({ id: 'g', label: 'Goblin' });

const shield = (over: object = {}) =>
  reactionWindow({
    id: ID,
    kind: ReactionKind.SHIELD,
    reactorId: 't',
    reactorIsPlayer: true,
    answerNow: true,
    openedAt: FIRST,
    openMs: 0n,
    ...over,
  } as never);

const read = (windows: ReactionWindow[], revision = 2): Encounter =>
  encounter({ revision, combatants: [toren, goblin], reactionWindows: windows });

function screen(state: CombatState, api: object) {
  return TestBed.runInInjectionContext(
    () =>
      new MasterAutoPass({
        api: fakeCombatClient(api as never),
        campaignId: () => 'c',
        encounter: () => state.shown(),
        isMaster: () => true,
        state: () => state,
      }),
  );
}

function setup(first: ReactionWindow[] = [shield()], offers: string[] = []) {
  vi.useFakeTimers({ now: new Date('2026-12-25T10:00:00Z') });
  const state = new CombatState();
  const enc = read(first);
  state.apply({
    ...enc,
    opportunityOffers: offers.map((id) => ({ id, reactorId: 't', moverId: 'g', forYou: true })),
  } as never);
  const api = {
    answerReaction: vi.fn(async () => ({ encounter: encounter({ revision: 1 }) })),
    skipOpportunity: vi.fn(async () => encounter({ revision: 1 })),
  };
  const pass = screen(state, api);
  TestBed.tick();
  let revision = 2;
  /** A later read of the combat, as the stream's heartbeat or a re-read brings it. */
  const reread = (...windows: ReactionWindow[]) => {
    state.apply(read(windows, ++revision));
    TestBed.tick();
  };
  const wait = (seconds: number) => vi.advanceTimersByTimeAsync(seconds * 1000);
  const passes = () => api.answerReaction.mock.calls.length;
  const keys = () => (api.answerReaction.mock.calls as unknown[][]).map((c) => c[4]);
  return { pass, state, api, reread, wait, passes, keys };
}

describe('the automatic pass counts the server’s clock', () => {
  afterEach(() => vi.useRealTimers());

  for (const seconds of [5, 13, 20]) {
    it(`passes at 30 s when the page reads the fight again at ${seconds} s`, async () => {
      const { reread, wait, passes, pass } = setup();
      await wait(seconds);
      reread(shield({ openMs: BigInt(seconds * 1000), unanswered: seconds >= 10 }));
      expect(pass.windowsLeft()[ID]).toBe(30 - seconds);
      await wait(29 - seconds);
      expect(passes()).toBe(0);
      await wait(1);
      expect(passes()).toBe(1);
    });
  }

  for (const age of [4, 20]) {
    it(`goes on after a reload at ${age} s`, async () => {
      const { wait, passes, pass } = setup([
        shield({ openMs: BigInt(age * 1000), unanswered: age >= 10 }),
      ]);
      expect(pass.windowsLeft()[ID]).toBe(30 - age);
      await wait(29 - age);
      expect(passes()).toBe(0);
      await wait(1);
      expect(passes()).toBe(1);
    });
  }

  it('passes at once a window three minutes old when the page opens', async () => {
    const { wait, keys } = setup([shield({ openMs: 180_000n, unanswered: true })]);
    await wait(1);
    expect(keys()).toEqual([FIRST_KEY]);
  });

  for (const marked of [4, 14]) {
    it(`waits 120 s from the mark of a die said at ${marked} s`, async () => {
      const { reread, wait, passes } = setup();
      await wait(marked);
      reread(
        shield({
          openMs: BigInt(marked * 1000),
          rolling: true,
          waitBeganAt: FIRST,
          waitedMs: 0n,
          unanswered: marked >= 10,
        }),
      );
      await wait(119);
      expect(passes()).toBe(0);
      await wait(1);
      expect(passes()).toBe(1);
    });
  }

  it('counts a die marked before the window’s turn came from the turn', async () => {
    const { pass } = setup([
      shield({ openMs: 10_000n, rolling: true, waitBeganAt: FIRST, waitedMs: 50_000n }),
    ]);
    expect(pass.windowsLeft()[ID]).toBe(110);
  });

  it('passes again after an undo gave the window a new start, though it never left the list', async () => {
    const { reread, wait, keys } = setup();
    await wait(30);
    expect(keys()).toEqual([FIRST_KEY]);
    reread(shield({ openedAt: SECOND }));
    await wait(29);
    expect(keys()).toEqual([FIRST_KEY]);
    await wait(1);
    expect(keys()).toEqual([FIRST_KEY, SECOND_KEY]);
    await wait(60);
    expect(keys()).toEqual([FIRST_KEY, SECOND_KEY]);
  });

  it('makes two tabs of the master send one pass: the same key', async () => {
    const { state, wait, keys } = setup();
    const other = {
      answerReaction: vi.fn(async () => ({ encounter: encounter({ revision: 1 }) })),
    };
    screen(state, other);
    TestBed.tick();
    await wait(30);
    expect(keys()).toEqual([FIRST_KEY]);
    expect((other.answerReaction.mock.calls as unknown[][]).map((c) => c[4])).toEqual([FIRST_KEY]);
  });

  it('runs no clock on a window the server gave no start, and never passes it', async () => {
    const { wait, passes, pass } = setup([shield({ openedAt: undefined })]);
    expect(pass.windowsLeft()).toEqual({});
    await wait(150);
    expect(passes()).toBe(0);
  });

  it('counts and passes an opportunity attack from its own entry’s start', async () => {
    const offer = shield({
      kind: ReactionKind.OPPORTUNITY,
      openMs: 20_000n,
      answerNow: true,
    });
    const { pass, api, wait } = setup([offer], [ID]);
    expect(pass.offersLeft()).toEqual({ [ID]: 10 });
    expect(pass.windowsLeft()).toEqual({});
    await wait(10);
    expect(api.skipOpportunity).toHaveBeenCalledWith('c', 'enc', ID, FIRST_KEY);
    expect(api.answerReaction).not.toHaveBeenCalled();
  });
});
