import { TestBed } from '@angular/core/testing';

import { HitRiderChoice } from '../../../gen/meurpg/play/v1/combat_pb';
import { MasterRule } from '../../../gen/meurpg/play/v1/rule_warning_pb';
import { CONNECT_TRANSPORT } from '../connect/transport';
import { CombatClient } from './combat-client';

describe('CombatClient useHitRider', () => {
  it('sends the rules the master confirmed, under another key, and none otherwise', async () => {
    TestBed.configureTestingModule({
      providers: [CombatClient, { provide: CONNECT_TRANSPORT, useValue: {} }],
    });
    const client = TestBed.inject(CombatClient);
    const sent: { confirmedRules?: MasterRule[]; idempotencyKey: string }[] = [];
    (client as unknown as { base: { client: unknown } }).base.client = {
      useHitRider: (req: (typeof sent)[number]) => {
        sent.push(req);
        return Promise.resolve({ encounter: { id: 'e' } });
      },
    };
    await client.turn.useHitRider('c', 'e', 'r', HitRiderChoice.APPLY);
    await client.turn.useHitRider('c', 'e', 'r', HitRiderChoice.APPLY, [
      MasterRule.ATTACK_GRAPPLE_SIZE,
    ]);
    expect(sent[0].confirmedRules).toBeUndefined();
    expect(sent[1].confirmedRules).toEqual([MasterRule.ATTACK_GRAPPLE_SIZE]);
    expect(sent[1].idempotencyKey).not.toBe(sent[0].idempotencyKey);
  });
});
