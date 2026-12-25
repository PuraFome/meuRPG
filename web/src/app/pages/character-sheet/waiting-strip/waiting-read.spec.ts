import { type Encounter, OpportunityOfferSchema } from '../../../../gen/meurpg/play/v1/combat_pb';
import { create } from '@bufbuild/protobuf';

import { encounter } from '../../../core/combat/combat-testing';
import { nextTurn } from '../../../../test-settle';
import { WaitingRead } from './waiting-read';

const fight = (mover: string): Encounter =>
  encounter({
    opportunityOffers: [
      create(OpportunityOfferSchema, { id: mover, moverLabel: mover, forYou: true }),
    ],
  });

/** Reads that the test answers by hand. */
function held() {
  const calls: { resolve: (e: Encounter | null) => void; reject: (e: unknown) => void }[] = [];
  const read = vi.fn(
    () => new Promise<Encounter | null>((resolve, reject) => calls.push({ resolve, reject })),
  );
  return { calls, read };
}

describe('WaitingRead', () => {
  const line = (w: WaitingRead) => w.question()?.line.split(' está')[0];

  it('reads once per burst: events during a read cause one more', async () => {
    const { calls, read } = held();
    const w = new WaitingRead(read);
    w.refresh('c');
    w.refresh('c');
    w.refresh('c');
    expect(read).toHaveBeenCalledTimes(1);
    calls[0].resolve(fight('Bram'));
    await nextTurn();
    expect(read).toHaveBeenCalledTimes(2);
    expect(line(w)).toBe('O Bram');
    calls[1].resolve(fight('Lyra'));
    await nextTurn();
    expect(read).toHaveBeenCalledTimes(2);
    expect(line(w)).toBe('A Lyra');
  });

  it('keeps what is shown when a read fails, and reads again for an event that came meanwhile', async () => {
    const { calls, read } = held();
    const w = new WaitingRead(read);
    w.refresh('c');
    calls[0].resolve(fight('Bram'));
    await nextTurn();
    w.refresh('c');
    w.refresh('c');
    calls[1].reject(new Error('down'));
    await nextTurn();
    expect(line(w)).toBe('O Bram');
    expect(read).toHaveBeenCalledTimes(3);
  });

  it('empties when the fight is over', async () => {
    const { calls, read } = held();
    const w = new WaitingRead(read);
    w.refresh('c');
    calls[0].resolve(fight('Bram'));
    await nextTurn();
    w.refresh('c');
    calls[1].resolve(null);
    await nextTurn();
    expect(w.question()).toBeNull();
  });

  it('drops the answer of a read made before it was cleared, after a newer one arrived', async () => {
    const { calls, read } = held();
    const w = new WaitingRead(read);
    w.refresh('c');
    w.clear();
    expect(w.question()).toBeNull();
    w.refresh('c');
    calls[1].resolve(fight('Lyra'));
    await nextTurn();
    calls[0].resolve(fight('Bram'));
    await nextTurn();
    expect(line(w)).toBe('A Lyra');
    expect(read).toHaveBeenCalledTimes(2);
  });
});
