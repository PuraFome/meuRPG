import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  PendingDamageStatus,
  ReactionKind,
  ReactionWindowStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { PendingDamages } from './pending-damages';

// PM-04, #1927: a save that a cast's damage asked holds "Aplicar" of its own creature, not of the cast's other targets.
describe('PendingDamages beside a save another target owes', () => {
  const damage = (targetId: string, castId = 'cast1') =>
    ({
      id: `p-${targetId}`,
      attackerId: 'mag',
      attackKey: 'spell:fireball',
      castId,
      targetId,
      status: PendingDamageStatus.ROLLED,
      diceCount: 8,
      diceSides: 6,
      amount: 9,
      parts: [],
      partRolls: [],
      steps: [],
    }) as never;

  function setup(targetId: string, kind = ReactionKind.CONCENTRATION_SAVE, castId = 'cast1') {
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient({}) }],
    });
    const enc = encounter({
      combatants: [
        combatant({ id: 'mag', label: 'Mago 1' }),
        combatant({ id: 'lir', label: 'Lira', kind: CombatantKind.PLAYER }),
        combatant({ id: 'kai', label: 'Kai', kind: CombatantKind.PLAYER }),
      ],
      reactionWindows: [
        {
          id: 'w1',
          kind,
          status: ReactionWindowStatus.UNSPECIFIED,
          reactorId: 'lir',
          reactorLabel: 'Lira',
          reactorIsPlayer: true,
          answerNow: true,
          trigger: { actorId: 'mag', actionKey: 'spell:fireball' },
          prompt: { case: undefined },
        },
      ],
    } as never);
    const fixture = TestBed.createComponent(PendingDamages);
    fixture.componentRef.setInput('pendings', [damage(targetId, castId)]);
    fixture.componentRef.setInput('applied', []);
    fixture.componentRef.setInput('encounter', enc);
    fixture.componentRef.setInput('campaignId', 'camp');
    fixture.componentRef.setInput('state', new CombatState());
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const apply = () => el.querySelector<HTMLButtonElement>('.dmg__apply')!;
    const off = () => apply().disabled || apply().getAttribute('aria-disabled') === 'true';
    return { el, off };
  }

  it('keeps "Aplicar" on for another target of the same cast', () => {
    const { el, off } = setup('kai');
    expect(off()).toBe(false);
    expect(el.textContent).not.toContain('Espere');
  });

  it('turns it off for the creature that owes the save, and says whom it waits for', () => {
    const { el, off } = setup('lir');
    expect(off()).toBe(true);
    expect(el.textContent).toContain('Espere o teste de concentração de Lira.');
  });

  it('turns it off for a damage of no cast', () => {
    const { el, off } = setup('kai', ReactionKind.CONCENTRATION_SAVE, '');
    expect(off()).toBe(true);
    expect(el.textContent).toContain('Espere o teste de concentração de Lira.');
  });

  it('turns it off while a window of another kind is open', () => {
    const { el, off } = setup('kai', ReactionKind.SHIELD);
    expect(off()).toBe(true);
    expect(el.textContent).toContain('Espere a reação de Lira.');
  });
});
