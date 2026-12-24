import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import {
  AttackDistance,
  GetTurnOptionsResponseSchema,
  ReadiedActionSchema,
  ReadiedKind,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { encounter } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { ReadiedAimList } from './readied-aim';

const { BESIDE, IN_REACH } = AttackDistance;
const answer = (beside: boolean) =>
  create(GetTurnOptionsResponseSchema, {
    attackTargets: [
      {
        attackKey: 'attack:bow',
        targets: [
          create(TargetInReachSchema, {
            combatantId: 'g1',
            label: 'Goblin 1',
            beside,
            atDistance: beside ? [{ distance: BESIDE }] : [{ distance: IN_REACH }],
          }),
        ],
        distances: [
          { distance: BESIDE, fromFt: 0, toFt: 5 },
          { distance: IN_REACH, fromFt: 0, toFt: 80 },
        ],
      },
    ],
  });

describe('ReadiedAimList: the fight moves on during a read', () => {
  it('reads again after it, for the revision that arrived', async () => {
    let first!: (value: unknown) => void;
    const turnOptions = vi.fn().mockResolvedValue(answer(true));
    turnOptions.mockReturnValueOnce(new Promise((resolve) => (first = resolve)));
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({ turnOptions }) }],
    });
    const fixture = TestBed.createComponent(ReadiedAimList);
    const inputs = {
      campaignId: 'c',
      encounterId: 'enc',
      readied: create(ReadiedActionSchema, {
        kind: ReadiedKind.ATTACK,
        actionKey: 'attack:bow',
        targetCombatantId: 'g1',
      }),
      encounter: encounter({ revision: 1 }),
      reactorId: 'me',
      master: false,
    };
    for (const [name, value] of Object.entries(inputs)) {
      fixture.componentRef.setInput(name, value);
    }
    fixture.detectChanges();
    fixture.componentRef.setInput('encounter', encounter({ revision: 2 }));
    fixture.detectChanges();
    first(answer(false));
    await settle(fixture);
    expect(turnOptions).toHaveBeenCalledTimes(2);
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('Vocês estão juntos');
  });
});
