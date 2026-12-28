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
  beforeEach(() => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }));
  afterEach(() => vi.useRealTimers());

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
});
