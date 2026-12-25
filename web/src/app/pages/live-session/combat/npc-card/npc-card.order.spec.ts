import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { NpcCard } from './npc-card';
import { cantripAttack, slot, spell, turnOptions } from './npc-spells-testing';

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
    expect(panelOf(el, '.offer')).toContain('spells');
    expect(
      el
        .querySelector('app-npc-spells')!
        .compareDocumentPosition(el.querySelector('app-npc-result')!),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

    await open(fixture, 'Ataques');
    expect(KEPT.filter((p) => !shownOnce(el, p))).toEqual([]);
    expect(panelOf(el, '.offer')).toContain('actions');
    expect(el.querySelector('.offer')).toBe(typed);
    expect(typed.value).toBe('Toren');
    const order = Array.from(el.querySelectorAll('.aim, app-npc-result, app-npc-standard'));
    expect(order.map((n) => (n.matches('.aim') ? 'aim' : n.localName))).toEqual([
      'aim',
      'app-npc-result',
      'app-npc-standard',
    ]);
    expect(el.querySelectorAll('[role="tabpanel"]')).toHaveLength(2);
  });

  it('leaves nothing behind in "Magias" when the combat turns to a map', async () => {
    const { fixture, el } = await hosted(false);
    await open(fixture, 'Magias');
    const panel = el.querySelector('app-npc-spells')!.closest('[role="tabpanel"]')!;
    expect(panel.querySelector('.tail')).not.toBeNull();

    fixture.componentInstance.theatre.set(false);
    await settle(fixture);
    expect(panel.querySelector('.tail')).toBeNull();
    expect(el.querySelectorAll('.tail')).toHaveLength(0);
  });

  it('keeps the notices and the offer form in "Magias" from 1280 px, where the rail has the numbers', async () => {
    const { fixture, el } = await hosted(true);
    await open(fixture, 'Magias');
    const stays = KEPT.filter((p) => p !== 'app-npc-numbers' && p !== 'app-master-spend');
    expect(stays.filter((p) => !shownOnce(el, p))).toEqual([]);
    expect(el.querySelector('app-npc-numbers, app-master-spend')).toBeNull();
  });
});
