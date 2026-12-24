import { TestBed } from '@angular/core/testing';

import { CoverDegree } from '../../../gen/meurpg/play/v1/combat_pb';
import { CONNECT_TRANSPORT } from '../connect/transport';
import { CombatClient } from './combat-client';
import { attackResult } from './combat-client-wire';

// Who stands beside whom on the wire (RN-25): what the answers carry reaches the screen, and the list goes whole.

function clientWith(calls: Record<string, unknown>): CombatClient {
  TestBed.configureTestingModule({
    providers: [CombatClient, { provide: CONNECT_TRANSPORT, useValue: {} }],
  });
  const client = TestBed.inject(CombatClient);
  (client as unknown as { base: { client: unknown } }).base.client = calls;
  return client;
}

describe('CombatClient: who stands beside whom', () => {
  it('hands on the pair an attack marked, and nothing when it marked none', () => {
    const answer = { encounter: { id: 'enc' }, roll: {} } as never;
    expect(attackResult({ ...(answer as object), nowBeside: true } as never).nowBeside).toBe(true);
    expect(attackResult(answer).nowBeside).toBeUndefined();
  });

  it('hands on whom a movement left', async () => {
    const client = clientWith({
      spendMovement: async () => ({
        encounter: { id: 'enc' },
        movementLeftDft: 100,
        leftIds: ['a', 'b'],
      }),
    });
    const res = await client.moves.spendMovement('c', 'e', 'x', 5, 'k');
    expect(res.leftIds).toEqual(['a', 'b']);
  });

  it('sends the cover and the whole list in one request that sets the list', async () => {
    const sent: unknown[] = [];
    const client = clientWith({
      setCombatantCover: async (req: unknown) => {
        sent.push(req);
        return { encounter: { id: 'enc' } };
      },
    });
    await client.moves.setCover('c', 'e', 'x', CoverDegree.HALF, ['a']);
    expect(sent[0]).toMatchObject({
      combatantId: 'x',
      cover: CoverDegree.HALF,
      setBeside: true,
      besideIds: ['a'],
    });
  });
});
