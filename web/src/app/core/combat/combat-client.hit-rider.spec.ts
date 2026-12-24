import { TestBed } from '@angular/core/testing';
import { Code, ConnectError } from '@connectrpc/connect';

import { HitRiderChoice } from '../../../gen/meurpg/play/v1/combat_pb';
import { MasterRule } from '../../../gen/meurpg/play/v1/rule_warning_pb';
import { CONNECT_TRANSPORT } from '../connect/transport';
import { CombatClient } from './combat-client';

describe('CombatClient useHitRider', () => {
  it('sends the rules the master confirmed, and again with the same key after a lost answer', async () => {
    TestBed.configureTestingModule({
      providers: [CombatClient, { provide: CONNECT_TRANSPORT, useValue: {} }],
    });
    const client = TestBed.inject(CombatClient);
    const sent: { confirmedRules?: MasterRule[]; idempotencyKey: string }[] = [];
    (client as unknown as { base: { client: unknown } }).base.client = {
      useHitRider: (req: (typeof sent)[number]) => {
        sent.push(req);
        return sent.length === 2
          ? Promise.reject(new ConnectError('lost', Code.Unavailable))
          : Promise.resolve({ encounter: { id: 'e' } });
      },
    };
    await client.turn.useHitRider('c', 'e', 'r', HitRiderChoice.APPLY);
    expect(sent[0].confirmedRules).toBeUndefined();
    const confirmed = [MasterRule.ATTACK_GRAPPLE_SIZE];
    await expect(
      client.turn.useHitRider('c', 'e', 'r', HitRiderChoice.APPLY, undefined, confirmed),
    ).rejects.toThrow();
    await client.turn.useHitRider('c', 'e', 'r', HitRiderChoice.APPLY);
    expect(sent.slice(1).map((r) => r.confirmedRules)).toEqual([confirmed, confirmed]);
    expect(sent[2].idempotencyKey).toBe(sent[1].idempotencyKey);
  });
});
