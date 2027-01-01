import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { NpcCard } from './npc-card';
import { cantripAttack, slot, spell, turnOptions } from './npc-spells-testing';

// The order of the parts of the NPC's card: the DOM order is the reading order. With a map and without one the attack
// form comes first, under the line of the last roll, and the numbers, the chips and "Movimento" follow it.

const PARTS = [
  'app-npc-result',
  'app-pending-damages',
  'app-attack-choice',
  '.aim',
  '.aim__roll',
  'app-npc-numbers',
  'app-npc-status',
  'app-recharge-notice',
  'app-sunlight-notice',
  'app-master-spend',
  'app-creature-actions',
  'app-npc-standard',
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
  const ORDER = [
    'app-npc-result',
    'app-pending-damages',
    'app-attack-choice',
    '.aim',
    '.aim__roll',
    'app-npc-numbers',
    'app-npc-status',
    'app-recharge-notice',
    'app-sunlight-notice',
    'app-master-spend',
    'app-creature-actions',
    'app-npc-standard',
    // The applied damages that can still be undone.
    'app-pending-damages',
  ];

  it('begins with the attack without a map, and the numbers and "Movimento" follow it', async () => {
    const { el, order } = await render(true);
    expect(order).toEqual(ORDER);
    expect(el.querySelector('.card__cap')).toBeNull();
  });

  it('has the same order with a map', async () => {
    const { el, order } = await render(false);
    // "Movimento" as a number to spend is the theatre's alone.
    expect(order).toEqual(ORDER.filter((p) => p !== 'app-master-spend'));
    expect(el.querySelector('.card__cap')?.textContent).toContain('Ataque');
  });
});

/** The page's part: the offer form and the legendary note come in by their slots. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [NpcCard],
  template: `<app-npc-card
    campaignId="c"
    [encounter]="enc"
    [subject]="subject"
    [state]="state"
    [options]="options"
    [theatre]="theatre()"
    [wide]="wide()"
  >
    <p legendary-slot class="legendary">Lendárias</p>
    <input offer-slot class="offer" aria-label="Oferta" />
  </app-npc-card>`,
})
class Host {
  readonly subject = combatant({ id: 'npc', label: 'Wight' });
  readonly enc = encounter({ combatants: [this.subject, combatant({ id: 't1', label: 'Toren' })] });
  readonly state = new CombatState();
  readonly options = turnOptions(
    [spell('spell:light', 'Luz', 0)],
    [cantripAttack('spell:fire-bolt', 'Raio de Fogo')],
    [slot(1, 2, 2)],
  );
  readonly theatre = signal(true);
  readonly wide = signal(false);
}

/** What is not the attack: on the screen once, whichever tab is open. */
const KEPT = [
  'app-npc-result',
  'app-npc-numbers',
  'app-npc-status',
  'app-recharge-notice',
  'app-sunlight-notice',
  '.legendary',
  'app-master-spend',
  '.offer',
];
/** Above the tabs, whichever is open: the last roll and the offer the master is filling in. */
const ABOVE = ['app-npc-result', '.offer'];

function shownOnce(el: HTMLElement, part: string): boolean {
  const all = el.querySelectorAll(part);
  return all.length === 1 && !all[0].closest('[hidden]');
}

async function hosted(wide: boolean) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [provideRouter([]), { provide: CombatClient, useValue: fakeCombatClient({}) }],
  });
  const fixture = TestBed.createComponent(Host);
  fixture.componentInstance.state.apply(fixture.componentInstance.enc);
  fixture.componentInstance.wide.set(wide);
  fixture.detectChanges();
  await fixture.whenStable();
  const card = fixture.debugElement.children[0].componentInstance as unknown as {
    last: { set(v: unknown): void };
  };
  card.last.set({
    roll: { attackKey: 'a1', targetId: 't1', d20: undefined },
    pending: null,
    subject: 'npc',
  });
  await settle(fixture);
  return { fixture, el: fixture.nativeElement as HTMLElement };
}

async function settle(f: ComponentFixture<Host>) {
  f.detectChanges();
  await f.whenStable();
}

async function open(f: ComponentFixture<Host>, name: string) {
  Array.from((f.nativeElement as HTMLElement).querySelectorAll<HTMLElement>('[role="tab"]'))
    .find((t) => t.textContent?.includes(name))!
    .click();
  await settle(f);
}

const panelOf = (el: HTMLElement, part: string) =>
  el.querySelector(part)?.closest('[role="tabpanel"]')?.id ?? '';

describe('NpcCard: without a map, what is not the attack stays with either tab', () => {
  it('follows the list of spells in "Magias" and goes back after the attack, without losing what was typed', async () => {
    const { fixture, el } = await hosted(false);
    const typed = el.querySelector<HTMLInputElement>('.offer')!;
    typed.value = 'Toren';

    await open(fixture, 'Magias');
    expect(KEPT.filter((p) => !shownOnce(el, p))).toEqual([]);
    expect(ABOVE.filter((p) => panelOf(el, p))).toEqual([]);
    expect(panelOf(el, 'app-npc-numbers')).toContain('spells');
    expect(
      el
        .querySelector('app-npc-spells')!
        .compareDocumentPosition(el.querySelector('app-npc-numbers')!),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

    await open(fixture, 'Ataques');
    expect(KEPT.filter((p) => !shownOnce(el, p))).toEqual([]);
    expect(panelOf(el, 'app-npc-numbers')).toContain('actions');
    expect(el.querySelector('.offer')).toBe(typed);
    expect(typed.value).toBe('Toren');
    const order = Array.from(el.querySelectorAll('app-npc-result, .offer, .aim, app-npc-standard'));
    expect(
      order.map((n) => (n.matches('.aim, .offer') ? n.className.split(' ')[0] : n.localName)),
    ).toEqual(['app-npc-result', 'offer', 'aim', 'app-npc-standard']);
    expect(el.querySelectorAll('[role="tabpanel"]')).toHaveLength(2);
  });

  it('keeps them with either tab on a map too', async () => {
    const { fixture, el } = await hosted(false);
    fixture.componentInstance.theatre.set(false);
    await open(fixture, 'Magias');
    expect(el.querySelectorAll('.tail')).toHaveLength(1);
    expect(panelOf(el, 'app-npc-numbers')).toContain('spells');
  });

  it('keeps the notices and the offer form in "Magias" from 1280 px, where the rail has the numbers', async () => {
    const { fixture, el } = await hosted(true);
    await open(fixture, 'Magias');
    const stays = KEPT.filter((p) => p !== 'app-npc-numbers' && p !== 'app-master-spend');
    expect(stays.filter((p) => !shownOnce(el, p))).toEqual([]);
    expect(el.querySelector('app-npc-numbers, app-master-spend')).toBeNull();
  });
});
