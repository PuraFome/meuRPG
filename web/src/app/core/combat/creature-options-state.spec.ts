import { Code, ConnectError } from '@connectrpc/connect';

import type { GetTurnOptionsResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import { fakeCombatClient } from './combat-client-testing';
import { CreatureOptionsState } from './creature-options-state';

const answer = (yourTurn: boolean) => Promise.resolve({ yourTurn } as GetTurnOptionsResponse);
const down = () => Promise.reject(new Error('down'));

function scripted(script: (() => Promise<GetTurnOptionsResponse>)[]) {
  const turnOptions = vi.fn(() => (script.shift() ?? down)());
  return { turnOptions, client: fakeCombatClient({ turnOptions }) };
}

describe('CreatureOptionsState', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    // The middle of the jitter: the plain wait.
    vi.spyOn(Math, 'random').mockReturnValue(0.5);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it('drops the options of the turn that ended', async () => {
    const state = new CreatureOptionsState();
    await state.load(scripted([() => answer(false)]).client, 'c', 'e', ['w'], 1, '1:a');
    const held = scripted([() => new Promise<GetTurnOptionsResponse>(() => {})]);
    void state.load(held.client, 'c', 'e', ['w'], 2, '1:w');
    expect(state.data().size).toBe(0);
    expect(state.settling()).toBe(true);
    state.clear();
    expect(state.settling()).toBe(false);
  });

  it('stays settling after a failed read and asks again', async () => {
    const state = new CreatureOptionsState();
    await state.load(scripted([() => answer(true)]).client, 'c', 'e', ['w'], 1, '1:w');
    const t = scripted([down, () => answer(false)]);
    await state.load(t.client, 'c', 'e', ['w'], 2, '1:w');
    expect(state.data().get('w')?.yourTurn).toBe(true);
    expect(state.settling()).toBe(true);
    await vi.advanceTimersByTimeAsync(1000);
    expect(state.data().get('w')?.yourTurn).toBe(false);
    expect(state.settling()).toBe(false);
  });

  it('settles on a refusal with no data for that creature, and asks no more', async () => {
    const turnOptions = vi.fn((_c: string, _e: string, id: string) =>
      id === 'w' ? Promise.reject(new ConnectError('gone', Code.NotFound)) : answer(true),
    );
    const state = new CreatureOptionsState();
    await state.load(fakeCombatClient({ turnOptions }), 'c', 'e', ['w', 'k'], 1, '1:w');
    expect(state.settling()).toBe(false);
    expect([...state.data().keys()]).toEqual(['k']);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(turnOptions).toHaveBeenCalledTimes(2);
  });

  it.each([Code.Aborted, Code.Internal])('asks again after the failure %s', async (code) => {
    const state = new CreatureOptionsState();
    const t = scripted([() => Promise.reject(new ConnectError('again', code)), () => answer(true)]);
    await state.load(t.client, 'c', 'e', ['w'], 1, '1:w');
    expect(state.settling()).toBe(true);
    await vi.advanceTimersByTimeAsync(1000);
    expect(state.data().get('w')?.yourTurn).toBe(true);
  });

  it('keeps what this turn had of a refused creature, and marks one with nothing read', async () => {
    const no = () => Promise.reject(new ConnectError('no', Code.PermissionDenied));
    const state = new CreatureOptionsState();
    await state.load(scripted([() => answer(true)]).client, 'c', 'e', ['w'], 1, '1:w');
    const t = scripted([no, no]);
    await state.load(t.client, 'c', 'e', ['w', 'k'], 2, '1:w');
    expect(state.data().get('w')?.yourTurn).toBe(true);
    expect([...state.unread()]).toEqual(['k']);
  });

  it('asks again only for the lost answer, not for the refused one', async () => {
    let lost = true;
    const turnOptions = vi.fn((_c: string, _e: string, id: string) => {
      if (id === 'w') {
        return Promise.reject(new ConnectError('gone', Code.NotFound));
      }
      const first = lost;
      lost = false;
      return first ? down() : answer(true);
    });
    const state = new CreatureOptionsState();
    await state.load(fakeCombatClient({ turnOptions }), 'c', 'e', ['w', 'k'], 1, '1:w');
    await vi.advanceTimersByTimeAsync(1000);
    expect(turnOptions.mock.calls.map((c) => c[2])).toEqual(['w', 'k', 'k']);
    expect(state.settling()).toBe(false);
  });
});
