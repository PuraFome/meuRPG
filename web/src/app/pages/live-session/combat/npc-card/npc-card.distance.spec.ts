import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import { AttackDistance, TargetInReachSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import type { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { NpcCard } from './npc-card';

const { BESIDE, IN_REACH, LONG } = AttackDistance;
const flat = (n: Element | null | undefined) => n?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

describe('NpcCard: the distance of the target without a map (nm-05 states 1 and 3)', () => {
  async function setup(beside = false) {
    TestBed.resetTestingModule();
    const rollAttack = vi.fn().mockRejectedValue(new Error('lost'));
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({ rollAttack }) }],
    });
    const fixture = TestBed.createComponent(NpcCard);
    const subject = combatant({ id: 'npc', label: 'Esqueleto' });
    const t = (id: string) =>
      create(TargetInReachSchema, {
        combatantId: id,
        label: id,
        beside,
        atDistance: [
          { distance: BESIDE, rollMode: RollMode.DISADVANTAGE },
          { distance: IN_REACH },
          { distance: LONG, rollMode: RollMode.DISADVANTAGE },
        ],
      });
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('encounter', encounter({ combatants: [subject] }));
    fixture.componentRef.setInput('subject', subject);
    fixture.componentRef.setInput('state', {
      apply: vi.fn(),
      removals: () => [],
      saves: () => [],
    } as unknown as CombatState);
    fixture.componentRef.setInput('options', {
      options: {
        attacks: [
          {
            attack: {
              key: 'a1',
              saveDc: 0,
              attackBonus: 4,
              namePt: 'Arco',
              damage: '1d6',
              rangeFt: 80,
              longRangeFt: 320,
              melee: false,
            },
          },
        ],
      },
      attackTargets: [
        {
          attackKey: 'a1',
          targets: [t('t1'), t('t2')],
          distances: [
            { distance: BESIDE, fromFt: 0, toFt: 5 },
            { distance: IN_REACH, fromFt: 0, toFt: 80 },
            { distance: LONG, fromFt: 80, toFt: 320 },
          ],
        },
      ],
      pendingDamages: [],
    } as never);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const card = fixture.componentInstance as unknown as { rollApp(): Promise<void> };
    const chosen = () => flat(el.querySelector('app-distance-row [aria-checked="true"]'));
    return { el, fixture, card, rollAttack, chosen };
  }

  it('asks under "Alvo" and sends the choice with the roll, and the d20 follows it', async () => {
    const s = await setup();
    expect(s.chosen()).toBe('check Ao alcance');
    Array.from(s.el.querySelectorAll<HTMLElement>('app-distance-row [role="radio"]'))[2].click();
    s.fixture.detectChanges();
    expect(s.el.querySelector('app-multi-roll')).not.toBeNull();
    await s.card.rollApp();
    expect(s.rollAttack.mock.calls[0][11]).toMatchObject({ distance: LONG });
  });

  it('opens on "Junto" for a pair already marked', async () => {
    const s = await setup(true);
    expect(s.chosen()).toContain('Junto');
    await s.card.rollApp();
    expect(s.rollAttack.mock.calls[0][11]).toMatchObject({ distance: BESIDE });
  });
});
