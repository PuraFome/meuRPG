import { Code, ConnectError } from '@connectrpc/connect';

import { onTestFinished } from 'vitest';

import type { GetTurnOptionsResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';
import { TurnOptionsState, turnOf } from './turn-options-state';
import { fakeCombatClient } from './combat-client-testing';

function api(answers: Promise<GetTurnOptionsResponse>[]): CombatClient {
  let i = 0;
  return fakeCombatClient({ turnOptions: () => answers[i++] });
}

describe('TurnOptionsState', () => {
  it('keeps the answer to the newest question', async () => {
    const state = new TurnOptionsState();
    let slow!: (r: GetTurnOptionsResponse) => void;
    const first = new Promise<GetTurnOptionsResponse>((resolve) => (slow = resolve));
    const fast = Promise.resolve({ yourTurn: true } as GetTurnOptionsResponse);
    const client = api([first, fast]);
    const a = state.load(client, 'c', 'e', 'x');
    await state.load(client, 'c', 'e', 'x');
    slow({ yourTurn: false } as GetTurnOptionsResponse);
    await a;
    expect(state.data()?.yourTurn).toBe(true);
  });

  it('keeps what it had when a question fails, and forgets on clear', async () => {
    const state = new TurnOptionsState();
    await state.load(
      api([Promise.resolve({ yourTurn: true } as GetTurnOptionsResponse)]),
      'c',
      'e',
      'x',
    );
    await state.load(api([Promise.reject(new Error('down'))]), 'c', 'e', 'x');
    expect(state.data()?.yourTurn).toBe(true);
    expect(state.settling()).toBe(true);
    state.clear();
    expect(state.data()).toBeNull();
  });

  it("does not show the last combatant's options while the next one's come", async () => {
    const state = new TurnOptionsState();
    const optionsA = { yourTurn: true } as GetTurnOptionsResponse;
    const client = fakeCombatClient({
      turnOptions: (_c: string, _e: string, id: string) =>
        id === 'A' ? Promise.resolve(optionsA) : new Promise<GetTurnOptionsResponse>(() => {}),
    });
    await state.load(client, 'c', 'e', 'A');
    expect(state.data()).toBe(optionsA);
    void state.load(client, 'c', 'e', 'B');
    expect(state.data()).toBeNull();
  });

  it("does not keep the last combatant's options when the next one's read fails", async () => {
    const state = new TurnOptionsState();
    await state.load(
      api([Promise.resolve({ yourTurn: true } as GetTurnOptionsResponse)]),
      'c',
      'e',
      'A',
    );
    await state.load(api([Promise.reject(new Error('down'))]), 'c', 'e', 'B');
    expect(state.data()).toBeNull();
  });
  it('shows a fresher answer that comes while a newer question is out, and settles with the last', async () => {
    const state = new TurnOptionsState();
    let first!: (r: GetTurnOptionsResponse) => void;
    let second!: (r: GetTurnOptionsResponse) => void;
    const client = api([
      new Promise<GetTurnOptionsResponse>((resolve) => (first = resolve)),
      new Promise<GetTurnOptionsResponse>((resolve) => (second = resolve)),
    ]);
    const a = state.load(client, 'c', 'e', 'x');
    const b = state.load(client, 'c', 'e', 'x');
    expect(state.settling()).toBe(true);
    first({ yourTurn: true } as GetTurnOptionsResponse);
    await a;
    // Newer than what was on screen (nothing): shown, though the second question is still out.
    expect(state.data()?.yourTurn).toBe(true);
    expect(state.settling()).toBe(true);
    second({ yourTurn: false } as GetTurnOptionsResponse);
    await b;
    expect(state.data()?.yourTurn).toBe(false);
    expect(state.settling()).toBe(false);
  });

  it('drops the options of the turn that ended while this turn’s come', async () => {
    const state = new TurnOptionsState();
    const old = { yourTurn: false, pendingDamages: [] } as unknown as GetTurnOptionsResponse;
    await state.load(api([Promise.resolve(old)]), 'c', 'e', 'x', 1, '1:a');
    void state.load(api([new Promise<GetTurnOptionsResponse>(() => {})]), 'c', 'e', 'x', 2, '1:x');
    expect(state.data()).toBeNull();
    expect(state.awaiting()).toBe(true);
  });

  it('keeps the rows of the same turn while they are read again', async () => {
    const state = new TurnOptionsState();
    const old = { yourTurn: true } as GetTurnOptionsResponse;
    await state.load(api([Promise.resolve(old)]), 'c', 'e', 'x', 1, '1:x');
    void state.load(api([new Promise<GetTurnOptionsResponse>(() => {})]), 'c', 'e', 'x', 2, '1:x');
    expect(state.data()).toBe(old);
    expect(state.settling()).toBe(true);
    state.clear();
  });

  describe('a read that failed', () => {
    beforeEach(() => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      // The middle of the jitter: the plain wait.
      vi.spyOn(Math, 'random').mockReturnValue(0.5);
    });
    afterEach(() => {
      vi.useRealTimers();
      vi.restoreAllMocks();
    });

    const down = () => Promise.reject(new Error('down'));
    const good = () => Promise.resolve({ yourTurn: true } as GetTurnOptionsResponse);
    function scripted(script: (() => Promise<GetTurnOptionsResponse>)[]) {
      const turnOptions = vi.fn(() => (script.shift() ?? down)());
      return { turnOptions, client: fakeCombatClient({ turnOptions }) };
    }

    it('stays loading and is asked again after a wait that grows to 30 s', async () => {
      const state = new TurnOptionsState();
      const t = scripted([]);
      await state.load(t.client, 'c', 'e', 'x');
      expect(state.settling()).toBe(true);
      expect(state.awaiting()).toBe(true);
      for (const [wait, calls] of [
        [1000, 2],
        [2000, 3],
        [4000, 4],
        [8000, 5],
        [16000, 6],
        [30000, 7],
        [30000, 8],
      ]) {
        await vi.advanceTimersByTimeAsync(wait - 1);
        expect(t.turnOptions).toHaveBeenCalledTimes(calls - 1);
        await vi.advanceTimersByTimeAsync(1);
        expect(t.turnOptions).toHaveBeenCalledTimes(calls);
      }
      state.clear();
    });

    it('settles once an answer comes', async () => {
      const state = new TurnOptionsState();
      const t = scripted([down, good]);
      await state.load(t.client, 'c', 'e', 'x');
      await vi.advanceTimersByTimeAsync(1000);
      expect(state.data()?.yourTurn).toBe(true);
      expect(state.settling()).toBe(false);
    });

    const hide = (state: 'hidden' | 'visible') => {
      vi.spyOn(document, 'visibilityState', 'get').mockReturnValue(state);
      document.dispatchEvent(new Event('visibilitychange'));
    };

    it('is asked one request at a time', async () => {
      const state = new TurnOptionsState();
      const t = scripted([down, () => new Promise<GetTurnOptionsResponse>(() => {})]);
      await state.load(t.client, 'c', 'e', 'x');
      await vi.advanceTimersByTimeAsync(1000);
      await vi.advanceTimersByTimeAsync(120000);
      state.retry();
      expect(t.turnOptions).toHaveBeenCalledTimes(2);
      state.clear();
    });

    it('is not asked while the page is hidden, and at once when it comes back', async () => {
      const state = new TurnOptionsState();
      const t = scripted([down, good]);
      await state.load(t.client, 'c', 'e', 'x');
      hide('hidden');
      await vi.advanceTimersByTimeAsync(120000);
      state.retry();
      expect(t.turnOptions).toHaveBeenCalledTimes(1);
      hide('visible');
      await vi.advanceTimersByTimeAsync(0);
      expect(t.turnOptions).toHaveBeenCalledTimes(2);
      expect(state.data()?.yourTurn).toBe(true);
    });

    it('that fails while the page is hidden waits for it to come back', async () => {
      const state = new TurnOptionsState();
      const t = scripted([down, good]);
      hide('hidden');
      await state.load(t.client, 'c', 'e', 'x');
      await vi.advanceTimersByTimeAsync(120000);
      expect(t.turnOptions).toHaveBeenCalledTimes(1);
      hide('visible');
      await vi.advanceTimersByTimeAsync(0);
      expect(t.turnOptions).toHaveBeenCalledTimes(2);
    });

    it('is asked at once when the connection returns', async () => {
      const state = new TurnOptionsState();
      const t = scripted([down, good]);
      await state.load(t.client, 'c', 'e', 'x');
      state.retry();
      await vi.advanceTimersByTimeAsync(0);
      expect(state.data()?.yourTurn).toBe(true);
      state.retry();
      expect(t.turnOptions).toHaveBeenCalledTimes(2);
    });

    it('is not asked again after a clear', async () => {
      const state = new TurnOptionsState();
      const t = scripted([]);
      await state.load(t.client, 'c', 'e', 'x');
      state.clear();
      await vi.advanceTimersByTimeAsync(60000);
      expect(t.turnOptions).toHaveBeenCalledTimes(1);
      expect(state.settling()).toBe(false);
    });
  });

  it('awaits the first answer for a combatant, not a new read of it, and still when it failed', async () => {
    const state = new TurnOptionsState();
    expect(state.awaiting()).toBe(false);
    const answer = () => Promise.resolve({ yourTurn: true } as GetTurnOptionsResponse);
    const first = state.load(api([answer()]), 'c', 'e', 'A');
    expect(state.awaiting()).toBe(true);
    await first;
    expect(state.awaiting()).toBe(false);
    const again = state.load(api([answer()]), 'c', 'e', 'A');
    expect(state.awaiting()).toBe(false);
    await again;
    const next = state.load(api([Promise.reject(new Error('down'))]), 'c', 'e', 'B');
    expect(state.awaiting()).toBe(true);
    await next;
    expect(state.awaiting()).toBe(true);
    void state.load(api([answer()]), 'c', 'e', 'C');
    state.clear();
    expect(state.awaiting()).toBe(false);
  });

  it.each([Code.Aborted, Code.Internal])(
    'keeps loading and asks again after the failure %s, which is no refusal',
    async (code) => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      const random = vi.spyOn(Math, 'random').mockReturnValue(0.5);
      onTestFinished(() => {
        vi.useRealTimers();
        random.mockRestore();
      });
      const state = new TurnOptionsState();
      const turnOptions = vi.fn(() => Promise.reject(new ConnectError('again', code)));
      await state.load(fakeCombatClient({ turnOptions }), 'c', 'e', 'x');
      expect(state.awaiting()).toBe(true);
      expect(state.unread()).toBe(false);
      await vi.advanceTimersByTimeAsync(1000);
      expect(turnOptions).toHaveBeenCalledTimes(2);
      state.clear();
    },
  );

  it.each([
    Code.NotFound,
    Code.PermissionDenied,
    Code.Unauthenticated,
    Code.FailedPrecondition,
    Code.InvalidArgument,
  ])('says it could not read them after the refusal %s', async (code) => {
    const state = new TurnOptionsState();
    const turnOptions = () => Promise.reject(new ConnectError('no', code));
    await state.load(fakeCombatClient({ turnOptions }), 'c', 'e', 'x');
    expect(state.settling()).toBe(false);
    expect(state.unread()).toBe(true);
  });

  it('keeps what this turn had when a new read is refused', async () => {
    const state = new TurnOptionsState();
    const old = { yourTurn: true } as GetTurnOptionsResponse;
    await state.load(api([Promise.resolve(old)]), 'c', 'e', 'x', 1, '1:x');
    const no = Promise.reject(new ConnectError('no', Code.NotFound));
    await state.load(api([no]), 'c', 'e', 'x', 2, '1:x');
    expect(state.data()).toBe(old);
    expect(state.settling()).toBe(false);
    expect(state.unread()).toBe(false);
  });

  it('ends the settling with no data on a refusal, and does not ask again', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    onTestFinished(() => void vi.useRealTimers());
    const state = new TurnOptionsState();
    const turnOptions = vi.fn(() => Promise.reject(new ConnectError('gone', Code.NotFound)));
    await state.load(fakeCombatClient({ turnOptions }), 'c', 'e', 'x');
    expect(state.settling()).toBe(false);
    expect(state.data()).toBeNull();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(turnOptions).toHaveBeenCalledTimes(1);
  });
});

const at = (round: number, turnGroupIds: string[], currentCombatantId = turnGroupIds[0] ?? '') => ({
  round,
  turnGroupIds,
  currentCombatantId,
});

describe('turnOf', () => {
  it('is the same turn while a member of the shared turn stays in the round', () => {
    const first = turnOf(at(2, ['b', 'c']));
    expect(turnOf(at(2, ['b']), first)).toBe(first);
    expect(turnOf(at(2, ['b', 'c']), first)).toBe(first);
    expect(turnOf(at(2, ['c', 'd']), first)).toBe(first);
    // Only the master's part runs: the player is sent no current combatant.
    expect(turnOf(at(2, ['b'], ''), first)).toBe(first);
  });

  it('is another turn with other members, or in another round', () => {
    const first = turnOf(at(2, ['b', 'c']));
    expect(turnOf(at(2, ['d']), first)).not.toBe(first);
    expect(turnOf(at(3, ['b', 'c']), first)).not.toBe(first);
    expect(turnOf(at(2, [], ''), first)).not.toBe(first);
  });
});
