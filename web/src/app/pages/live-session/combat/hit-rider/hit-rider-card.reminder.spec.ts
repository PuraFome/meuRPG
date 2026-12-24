import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { describe, expect, it } from 'vitest';

import {
  CombatantSchema,
  HitRiderChoice,
  HitRiderKind,
  HitRiderOfferSchema,
  type HitRiderOffer,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { creaturesProvider } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { HitRiderCard, type RiderPick } from './hit-rider-card';

const brisa = create(CombatantSchema, { id: 'brisa', label: 'Brisa' });

const goblin = create(CombatantSchema, { id: 'sombra', label: 'Sombra' });
const goblin2 = create(CombatantSchema, { id: 'vulto', label: 'Vulto' });

const offer = (over: MessageInitShape<typeof HitRiderOfferSchema> = {}) =>
  create(HitRiderOfferSchema, {
    id: 'm1',
    kind: HitRiderKind.REMINDER,
    targetId: 'brisa',
    actionKey: 'monster:shadow#strength-drain',
    actionNamePt: 'Drenar força',
    text: 'Hit: the target is weakened.',
    ...over,
  });

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [HitRiderCard],
  template: `<button id="elsewhere">fora</button>
    <app-hit-rider-card
      [offers]="offers()"
      [combatants]="[brisa, shadow, wraith]"
      [master]="master()"
      [busy]="busy()"
      (answer)="picks.push($event)"
      (answered)="answered = answered + 1"
    />`,
})
class Host {
  readonly offers = signal<HitRiderOffer[]>([]);
  readonly master = signal(true);
  readonly busy = signal(false);
  brisa = brisa;
  shadow = goblin;
  wraith = goblin2;
  answered = 0;
  picks: RiderPick[] = [];
}

async function open(offers: HitRiderOffer[] = [], master = true) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [creaturesProvider({})] });
  const fixture = TestBed.createComponent(Host);
  const host = fixture.componentInstance;
  host.master.set(master);
  host.offers.set(offers);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const plain = (n: Element | null | undefined) =>
    (n?.textContent ?? '').replace(/\s+/g, ' ').trim();
  const cards = () => [...root.querySelectorAll<HTMLElement>('[data-testid="hit-reminder"]')];
  const card = () => cards()[0] ?? null;
  const sentence = () => plain(card()?.querySelector('.rider__hint'));
  const region = () => root.querySelector<HTMLElement>('[data-testid="reminder-said"]');
  const change = async (...next: HitRiderOffer[]) => {
    host.offers.set(next);
    await settle(fixture);
    await settle(fixture);
  };
  return { fixture, host, root, card, cards, sentence, region, change, plain };
}

const REST = 'O app não faz o resto deste ataque: leia e resolva na mesa.';
const save = (over: MessageInitShape<typeof HitRiderOfferSchema> = {}) =>
  offer({
    id: 's1',
    kind: HitRiderKind.CREATURE,
    saveDc: 10,
    actionNamePt: 'Garras',
    actionKey: 'monster:ghoul#claws',
    ...over,
  });

describe('HitRiderCard: the reminder of what the text says after the hit', () => {
  it('names the attack and the target, says the app does not do the rest, and shows the SRD text', async () => {
    const t = await open([offer()]);
    expect(t.card()!.getAttribute('aria-label')).toBe('Drenar força em Brisa');
    expect(t.sentence()).toBe('O app não faz o resto deste ataque: leia e resolva na mesa.');
    expect(t.plain(t.card())).toContain('Texto do SRD, em inglês');
    expect(t.card()!.querySelector('[lang="en"]')!.textContent).toContain('weakened');
    expect([...t.card()!.querySelectorAll('button')].map((b) => b.textContent!.trim())).toEqual([
      'Fechar o lembrete',
    ]);
  });

  it('says the target is at 0 hit points', async () => {
    const t = await open([offer({ targetAtZero: true })]);
    expect(t.sentence()).toBe(
      'Brisa caiu a 0 PV. O app não faz o resto deste ataque: leia e resolva na mesa.',
    );
  });

  it('says an attack with no damage hit, with a form that fits any name', async () => {
    const t = await open([offer({ noDamage: true, actionNamePt: 'Teia' })]);
    expect(t.sentence()).toBe(
      'O ataque Teia acertou e não tem dano. O app não faz o resto: leia e resolva na mesa.',
    );
  });

  it("tags a table creature's text as the sheet's, not the SRD's and not English", async () => {
    const t = await open([offer({ actionKey: 'creature:sombra@mesa#dreno' })]);
    expect(t.plain(t.card())).toContain('Texto da ficha');
    expect(t.plain(t.card())).not.toContain('SRD');
    expect(t.card()!.querySelector('[lang]')).toBeNull();
  });

  it('says a hit with no damage even on a target at 0 hit points', async () => {
    const t = await open([offer({ noDamage: true, targetAtZero: true, actionNamePt: 'Teia' })]);
    expect(t.sentence()).toBe(
      'O ataque Teia acertou e não tem dano. O app não faz o resto: leia e resolva na mesa.',
    );
  });

  it('has its live region on the page before the reminder, and says the newest one there', async () => {
    const t = await open();
    const region = t.region()!;
    expect(region.getAttribute('role')).toBe('status');
    expect(t.plain(region)).toBe('');
    await t.change(offer());
    expect(t.region()).toBe(region);
    expect(t.plain(region)).toBe(REST);
    expect(t.card()!.querySelector('[role="status"]')).toBeNull();
    await t.change(offer(), offer({ id: 'm2', targetAtZero: true }));
    expect(t.plain(region)).toBe(`Brisa caiu a 0 PV. ${REST}`);
    await t.change(offer());
    expect(t.plain(region)).toBe('');
  });

  it('does not announce a reminder that was open when the page loaded', async () => {
    const t = await open([offer()]);
    expect(t.card()).not.toBeNull();
    expect(t.plain(t.region())).toBe('');
  });

  it('closes with DECLINE, and opening it does not move the focus', async () => {
    const t = await open();
    const elsewhere = t.root.querySelector<HTMLButtonElement>('#elsewhere')!;
    document.body.appendChild(t.root);
    elsewhere.focus();
    await t.change(offer());
    expect(t.card()).not.toBeNull();
    expect(document.activeElement).toBe(elsewhere);
    t.card()!.querySelector('button')!.click();
    expect(t.host.picks).toEqual([{ id: 'm1', choice: HitRiderChoice.DECLINE }]);
    t.root.remove();
  });

  it('tells two reminders apart in the names of their buttons', async () => {
    const t = await open([
      offer({ attackerId: 'sombra' }),
      offer({ id: 'm2', attackerId: 'vulto' }),
    ]);
    expect(t.cards().map((c) => c.querySelector('button')!.getAttribute('aria-label'))).toEqual([
      'Fechar o lembrete: Drenar força, de Sombra em Brisa',
      'Fechar o lembrete: Drenar força, de Vulto em Brisa',
    ]);
  });

  it('sends the focus to the next offer after closing, and to the page when none is left', async () => {
    const t = await open([offer(), save()]);
    document.body.appendChild(t.root);
    const close = () => t.card()!.querySelector<HTMLButtonElement>('button')!;
    close().focus();
    close().click();
    await t.change(save());
    expect(document.activeElement?.textContent?.trim()).toBe('Aplicar');
    expect(t.host.answered).toBe(0);
    await t.change(offer());
    close().focus();
    close().click();
    await t.change();
    expect(t.host.answered).toBe(1);
    t.root.remove();
  });

  it('keeps the focus on the button while the close runs and after it fails', async () => {
    const t = await open([offer()]);
    document.body.appendChild(t.root);
    const button = t.card()!.querySelector('button')!;
    button.focus();
    button.click();
    t.host.busy.set(true);
    await settle(t.fixture);
    expect(button.disabled).toBe(false);
    expect(button.getAttribute('aria-disabled')).toBe('true');
    button.click();
    expect(t.host.picks.length).toBe(1);
    t.host.busy.set(false);
    await settle(t.fixture);
    expect(document.activeElement).toBe(button);
    expect(t.host.answered).toBe(0);
    t.root.remove();
  });

  it('keeps the save offer and opens its text in place; without a text it has no button', async () => {
    const t = await open([save()]);
    const button = () =>
      [...t.root.querySelectorAll('button')].find((b) => b.textContent!.includes('Texto do SRD'));
    expect(button()!.getAttribute('aria-expanded')).toBe('false');
    const panel = t.root.querySelector<HTMLElement>(`#${button()!.getAttribute('aria-controls')}`)!;
    expect(panel.hidden).toBe(true);
    button()!.click();
    await settle(t.fixture);
    expect(button()!.getAttribute('aria-expanded')).toBe('true');
    expect(panel.hidden).toBe(false);
    expect(t.plain(panel)).toContain('Texto do SRD, em inglês');
    expect(t.card()).toBeNull();

    const none = await open([save({ text: '' })]);
    expect(none.plain(none.root)).not.toContain('Texto do SRD');
  });

  it("shows no reminder on a player's page, even for one in the list", async () => {
    const t = await open([], false);
    await t.change(offer());
    expect(t.card()).toBeNull();
    expect(t.plain(t.region())).toBe('');
    expect(t.plain(t.root)).not.toContain('Texto');
    expect(t.plain(t.root)).not.toContain('lembrete');
  });
});
