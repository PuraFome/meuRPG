import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';
import { vi } from 'vitest';

import {
  CombatantKind,
  GetMoveOptionsResponseSchema,
  MoveMode,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { fakeCombatClient } from '../../../core/combat/combat-client-testing';
import { CombatState } from '../../../core/combat/combat-state';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { MoveFlow } from './move-flow';

const flyer = combatant({ id: 'g', label: 'Gárgula', speedFlyFt: 60, col: 2, row: 2 });
const other = combatant({ id: 'z', label: 'Zumbi', col: 5, row: 5 });

function setup(
  isMaster: boolean,
  who = flyer,
  more: (typeof flyer)[] = [],
  answer: object = {},
  owner: object = { kind: CombatantKind.PLAYER, mine: true },
) {
  const current = isMaster ? who : { ...who, ...owner };
  const now = encounter({
    combatants: [current, other, ...more],
    currentCombatantId: current.id,
    turnGroupIds: [current.id, ...more.map((c) => c.id)],
  });
  const state = new CombatState();
  state.apply(now);
  const moving = signal(false);
  const move = vi.fn(async () => ({
    encounter: now,
    stoppedEarly: false,
    lockedDoor: false,
    provoked: false,
  }));
  const moveOptions = vi.fn(
    async (_c: string, _e: string, _id: string, _j?: unknown, mode?: MoveMode) =>
      create(GetMoveOptionsResponseSchema, {
        movementLeftDft: 100,
        mode: mode || MoveMode.FLY,
        modeChoice: true,
        walkLeftDft: 100,
        flyLeftDft: 400,
        ...answer,
      }),
  );
  const flow = TestBed.runInInjectionContext(
    () =>
      new MoveFlow({
        api: fakeCombatClient({ move, moveOptions }),
        calls: {
          busy: signal(false),
          error: signal(''),
          refreshAfter: async () => undefined,
          say: async () => undefined,
        },
        campaignId: () => 'c',
        encounter: () => state.encounter(),
        state: () =>
          ({
            moving,
            mapOpen: signal(false),
            apply: state.apply.bind(state),
            applyMove: state.applyMove.bind(state),
          }) as unknown as CombatState,
        own: () => (isMaster ? null : current),
        isMaster: () => isMaster,
        active: () => true,
        theatre: () => false,
        options: () => null,
        creatureOptions: () => new Map(),
        takeAction: async () => true,
        openSpend: () => undefined,
      }),
  );
  const settle = async () => {
    TestBed.tick();
    await Promise.resolve();
    await Promise.resolve();
    TestBed.tick();
  };
  return { flow, move, moveOptions, moving, settle, state, now };
}

describe('MoveFlow: the way of a creature that walks and flies (#1229)', () => {
  it("reads the master's two numbers with the reach off", async () => {
    const { flow, moveOptions, settle } = setup(true);
    await settle();
    expect(moveOptions).toHaveBeenCalledWith('c', 'enc', 'g', undefined);
    expect(flow.ways.ofMaster()).toEqual([
      {
        id: 'g',
        name: 'Gárgula',
        selected: MoveMode.FLY,
        walkDft: 100,
        flyDft: 400,
        takeOffBlocked: false,
      },
    ]);
    expect(flow.masterReach()).toBeNull();
  });

  it('asks nothing with the reach off for one that does not fly', async () => {
    const { moveOptions, settle } = setup(true, { ...flyer, speedFlyFt: 0 });
    await settle();
    expect(moveOptions).not.toHaveBeenCalled();
  });

  it('reads and drags in the way chosen; another token and a forced move go as before', async () => {
    const { flow, move, moveOptions, settle } = setup(true);
    await settle();
    flow.ways.setMaster('g', MoveMode.WALK);
    await settle();
    expect(move).not.toHaveBeenCalled();
    expect(moveOptions).toHaveBeenLastCalledWith('c', 'enc', 'g', undefined, MoveMode.WALK);
    await flow.drop({ id: 'g', col: 3, row: 2 });
    expect(move.mock.calls[0]).toEqual([
      'c',
      'enc',
      'g',
      3,
      2,
      undefined,
      undefined,
      false,
      '',
      false,
      MoveMode.WALK,
    ]);
    await flow.drop({ id: 'z', col: 6, row: 5 });
    expect(move.mock.calls[1]).toHaveLength(9);
    flow.forcedMove.set(true);
    await flow.drop({ id: 'g', col: 4, row: 2 });
    expect(move.mock.calls[2]).toHaveLength(9);
  });

  it.each([
    { does: 'lands', airborne: true, way: MoveMode.WALK, back: MoveMode.FLY },
    { does: 'lifts', airborne: false, way: MoveMode.FLY, back: MoveMode.WALK },
  ])(
    '$does a creature where it stands: dropped on its own square with the other way chosen',
    async ({ airborne, way, back }) => {
      const who = { ...flyer, airborne, movementLeftDft: 0, movementLeftFt: 0 };
      const answer = { mode: airborne ? MoveMode.FLY : MoveMode.WALK };
      const { flow, move, settle } = setup(true, who, [], answer);
      await settle();
      const own = { id: 'g', col: 2, row: 2 };
      // Nothing chosen, then the way it is already in: nothing to change, so nothing goes.
      await flow.drop(own);
      flow.ways.setMaster('g', back);
      await settle();
      await flow.drop(own);
      expect(move).not.toHaveBeenCalled();
      flow.ways.setMaster('g', way);
      await settle();
      await flow.drop(own);
      expect(move.mock.calls).toEqual([
        ['c', 'enc', 'g', 2, 2, undefined, undefined, false, '', false, way],
      ]);
    },
  );

  it('sends nothing for a forced drag back to the same square, and keeps the box', async () => {
    const { flow, move, settle } = setup(true, { ...flyer, airborne: true });
    await settle();
    flow.ways.setMaster('g', MoveMode.WALK);
    await settle();
    flow.forcedMove.set(true);
    await flow.drop({ id: 'g', col: 2, row: 2 });
    expect(move).not.toHaveBeenCalled();
    expect(flow.forcedMove()).toBe(true);
  });

  it("sends the player's walk in the way the page shows", async () => {
    const { flow, move, moving, settle } = setup(false);
    flow.open();
    await settle();
    expect(moving()).toBe(true);
    expect(flow.ways.ofMover()?.selected).toBe(MoveMode.FLY);
    flow.ways.setMover(MoveMode.WALK);
    await settle();
    await flow.confirmMove({ col: 2, row: 2 });
    expect(move.mock.calls[0].slice(7)).toEqual([false, '', false, MoveMode.WALK]);
  });

  const second = combatant({ id: 'g2', label: 'Gárgula 2', speedFlyFt: 60, col: 7, row: 7 });

  it('has a choice for each creature whose drag is paid, a second one of a joint turn too', async () => {
    const { flow, move, settle } = setup(true, flyer, [second]);
    await settle();
    await settle();
    expect(flow.ways.ofMaster().map((w) => w.id)).toEqual(['g', 'g2']);
    flow.ways.setMaster('g2', MoveMode.WALK);
    await settle();
    await flow.drop({ id: 'g2', col: 7, row: 8 });
    expect(move.mock.calls[0].slice(7)).toEqual([false, '', false, MoveMode.WALK]);
  });

  it("has no choice for a player's creature that is not the current one, whose drag is free", async () => {
    const familiar = { ...second, kind: CombatantKind.CREATURE, ownerCharacterId: 'char-player' };
    const { flow, move, settle } = setup(true, flyer, [familiar]);
    await settle();
    await settle();
    expect(flow.ways.ofMaster().map((w) => w.id)).toEqual(['g']);
    await flow.drop({ id: 'g2', col: 7, row: 8 });
    expect(move.mock.calls[0]).toHaveLength(9);
  });

  it('keeps "Voando" on for the master whatever the take-off says', async () => {
    const { flow, settle } = setup(true, flyer, [], { takeOffBlocked: true });
    await settle();
    expect(flow.ways.ofMaster()[0].takeOffBlocked).toBe(false);
  });

  it('forgets the way when the turn changes', async () => {
    const { flow, settle, state, now } = setup(true);
    await settle();
    flow.ways.setMaster('g', MoveMode.WALK);
    await settle();
    expect(flow.ways.chosen('g')).toBe(MoveMode.WALK);
    state.apply({ ...now, round: now.round + 1, revision: now.revision + 1 });
    await settle();
    expect(flow.ways.chosen('g')).toBe(MoveMode.UNSPECIFIED);
  });

  it('shows names only when the read of the chosen way fails', async () => {
    const { flow, moveOptions, settle } = setup(false);
    flow.open();
    await settle();
    moveOptions.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    flow.ways.setMover(MoveMode.WALK);
    await settle();
    await settle();
    expect(flow.ways.ofMover()).toMatchObject({
      selected: MoveMode.WALK,
      walkDft: null,
      flyDft: null,
    });
  });

  it('drops a way the server refuses and reads again with none', async () => {
    const { flow, moveOptions, settle } = setup(false);
    flow.open();
    await settle();
    moveOptions.mockRejectedValueOnce(new ConnectError('no', Code.FailedPrecondition));
    flow.ways.setMover(MoveMode.WALK);
    await settle();
    await settle();
    expect(flow.ways.chosen('g')).toBe(MoveMode.UNSPECIFIED);
    expect(moveOptions).toHaveBeenLastCalledWith('c', 'enc', 'g', undefined);
  });

  it('never sends "Voando" with a jump, and sends the way on foot with it', async () => {
    const { flow, move, settle } = setup(false);
    flow.open();
    await settle();
    await flow.confirmJump({ kind: 'high', heightDft: 30 });
    expect(move.mock.calls[0]).toHaveLength(7);
    flow.ways.setMover(MoveMode.WALK);
    await settle();
    await flow.confirmJump({ kind: 'long', square: { col: 3, row: 2 } });
    expect((move.mock.calls as unknown[][])[1][6]).toBeTruthy();
    expect(move.mock.calls[1].slice(7)).toEqual([false, '', false, MoveMode.WALK]);
  });

  it('keeps "Mover" for a creature in the air with nothing left that may choose, and not for one that may not', async () => {
    const spent = { ...flyer, airborne: true, movementLeftDft: 0, movementLeftFt: 0 };
    const may = setup(false, spent);
    await may.settle();
    expect(may.flow.landing.may('g')).toBe(true);
    TestBed.resetTestingModule();
    const hovers = setup(false, spent, [], { modeChoice: false });
    await hovers.settle();
    expect(hovers.flow.landing.may('g')).toBe(false);
  });

  it('keeps "Mover" for a player\'s familiar in the air with nothing left, and asks nothing for one of someone else', async () => {
    const spent = { ...flyer, airborne: true, movementLeftDft: 0, movementLeftFt: 0 };
    const creature = { kind: CombatantKind.CREATURE, mine: false };
    const familiar = setup(false, spent, [], {}, { ...creature, controlledByMe: true });
    await familiar.settle();
    expect(familiar.flow.landing.may('g')).toBe(true);
    TestBed.resetTestingModule();
    const others = setup(false, spent, [], {}, { ...creature, controlledByMe: false });
    await others.settle();
    expect(others.flow.landing.may('g')).toBe(false);
    expect(others.moveOptions).not.toHaveBeenCalled();
  });
});
