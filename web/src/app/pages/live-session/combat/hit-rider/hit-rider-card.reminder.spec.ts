import { ChangeDetectionStrategy, Component } from '@angular/core';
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
    <app-hit-rider-card [offers]="offers" [combatants]="[brisa]" (answer)="picks.push($event)" />`,
})
class Host {
  offers: HitRiderOffer[] = [];
  brisa = brisa;
  picks: RiderPick[] = [];
}

async function open(...offers: HitRiderOffer[]) {
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({ providers: [creaturesProvider({})] });
  const fixture = TestBed.createComponent(Host);
  fixture.componentInstance.offers = offers;
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const plain = (n: Element | null | undefined) =>
    (n?.textContent ?? '').replace(/\s+/g, ' ').trim();
  const card = () => root.querySelector<HTMLElement>('[data-testid="hit-reminder"]');
  const sentence = () => plain(card()?.querySelector('[role="status"]'));
  return { fixture, root, card, sentence, plain };
}

describe('HitRiderCard: the reminder of what the text says after the hit', () => {
  it('names the attack and the target, says the app does not do the rest, and shows the SRD text', async () => {
    const t = await open(offer());
    expect(t.card()!.getAttribute('aria-label')).toBe('Drenar força em Brisa');
    expect(t.sentence()).toBe('O app não faz o resto deste ataque: leia e resolva na mesa.');
    expect(t.plain(t.card())).toContain('Texto do SRD, em inglês');
    expect(t.card()!.querySelector('[lang="en"]')!.textContent).toContain('weakened');
    expect([...t.card()!.querySelectorAll('button')].map((b) => b.textContent!.trim())).toEqual([
      'Fechar o lembrete',
    ]);
  });

  it('says the target is at 0 hit points', async () => {
    const t = await open(offer({ targetAtZero: true }));
    expect(t.sentence()).toBe(
      'Brisa caiu a 0 PV. O app não faz o resto deste ataque: leia e resolva na mesa.',
    );
  });

  it('says an attack with no damage hit, with a form that fits any name', async () => {
    const t = await open(offer({ noDamage: true, actionNamePt: 'Teia' }));
    expect(t.sentence()).toBe(
      'O ataque Teia acertou e não tem dano. O app não faz o resto: leia e resolva na mesa.',
    );
  });

  it("tags a table creature's text as the sheet's, not the SRD's and not English", async () => {
    const t = await open(offer({ actionKey: 'creature:sombra@mesa#dreno' }));
    expect(t.plain(t.card())).toContain('Texto da ficha');
    expect(t.plain(t.card())).not.toContain('SRD');
    expect(t.card()!.querySelector('[lang]')).toBeNull();
  });

  it('closes with DECLINE, and opening it does not move the focus', async () => {
    const t = await open();
    const elsewhere = t.root.querySelector<HTMLButtonElement>('#elsewhere')!;
    document.body.appendChild(t.root);
    elsewhere.focus();
    t.fixture.componentInstance.offers = [offer()];
    t.fixture.changeDetectorRef.markForCheck();
    await settle(t.fixture);
    expect(t.card()).not.toBeNull();
    expect(document.activeElement).toBe(elsewhere);
    t.card()!.querySelector('button')!.click();
    expect(t.fixture.componentInstance.picks).toEqual([
      { id: 'm1', choice: HitRiderChoice.DECLINE },
    ]);
    t.root.remove();
  });

  it('keeps the save offer and opens its text in place; without a text it has no button', async () => {
    const save = (over = {}) =>
      offer({
        kind: HitRiderKind.CREATURE,
        saveDc: 10,
        actionNamePt: 'Garras',
        actionKey: 'monster:ghoul#claws',
        ...over,
      });
    const t = await open(save());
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

    const none = await open(save({ text: '' }));
    expect(none.plain(none.root)).not.toContain('Texto do SRD');
  });

  it("shows no reminder on a player's page, which only gets the monk's offers", async () => {
    const t = await open(offer({ kind: HitRiderKind.STUNNING_STRIKE, text: '', actionKey: '' }));
    expect(t.card()).toBeNull();
    expect(t.plain(t.root)).not.toContain('Texto');
    expect(t.plain(t.root)).not.toContain('lembrete');
  });
});
