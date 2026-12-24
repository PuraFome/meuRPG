import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { NpcCard } from './npc-card';

// The order of the parts of the NPC's card: the DOM order is the reading order. Without a map the attack comes first
// and the numbers, the chips and "Movimento" follow its result; on a map they stand above it, as they always did.

const PARTS = [
  'app-attack-choice',
  '.aim',
  '.aim__roll',
  'app-npc-result',
  'app-npc-numbers',
  'app-npc-status',
  'app-recharge-notice',
  'app-sunlight-notice',
  'app-master-spend',
  'app-creature-actions',
  'app-npc-standard',
  'app-pending-damages',
];

async function render(theatre: boolean) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [provideRouter([]), { provide: CombatClient, useValue: fakeCombatClient({}) }],
  });
  const subject = combatant({ id: 'npc', label: 'Wight' });
  const enc = encounter({ combatants: [subject, combatant({ id: 't1', label: 'Toren' })] });
  const state = new CombatState();
  state.apply(enc);
  const fixture = TestBed.createComponent(NpcCard);
  fixture.componentRef.setInput('campaignId', 'c');
  fixture.componentRef.setInput('encounter', enc);
  fixture.componentRef.setInput('subject', subject);
  fixture.componentRef.setInput('state', state);
  fixture.componentRef.setInput('theatre', theatre);
  fixture.componentRef.setInput('options', {
    options: {
      attacks: [
        { attack: { key: 'a1', saveDc: 0, attackBonus: 4, namePt: 'Espada', damage: '1d8' } },
      ],
    },
    attackTargets: [{ attackKey: 'a1', targets: [{ combatantId: 't1', label: 'Toren' }] }],
    spellTargets: [],
    pendingDamages: [],
  });
  fixture.detectChanges();
  await fixture.whenStable();
  const card = fixture.componentInstance as unknown as { last: { set(v: unknown): void } };
  card.last.set({
    roll: { attackKey: 'a1', targetId: 't1', d20: undefined },
    pending: null,
    subject: 'npc',
  });
  fixture.detectChanges();
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const order = Array.from(el.querySelectorAll(PARTS.join(', '))).map((n) =>
    PARTS.find((p) => n.matches(p)),
  );
  return { el, order };
}

describe('NpcCard: the order of its parts', () => {
  it('begins with the attack without a map, and the numbers and "Movimento" follow the result', async () => {
    const { el, order } = await render(true);
    expect(order).toEqual([
      'app-attack-choice',
      '.aim',
      '.aim__roll',
      'app-npc-result',
      'app-npc-numbers',
      'app-npc-status',
      'app-recharge-notice',
      'app-sunlight-notice',
      'app-master-spend',
      'app-creature-actions',
      'app-npc-standard',
      'app-pending-damages',
    ]);
    expect(el.querySelector('.card__cap')).toBeNull();
  });

  it('keeps the order of a map: the numbers above the attack, the result after the standard actions', async () => {
    const { el, order } = await render(false);
    expect(order).toEqual([
      'app-npc-numbers',
      'app-npc-status',
      'app-recharge-notice',
      'app-sunlight-notice',
      'app-attack-choice',
      '.aim',
      '.aim__roll',
      'app-creature-actions',
      'app-npc-standard',
      'app-npc-result',
      'app-pending-damages',
    ]);
    expect(el.querySelector('.card__cap')?.textContent).toContain('Ataque');
  });
});
