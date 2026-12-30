// The master's correction of an initiative in the order of a running fight (#1668).
import { TestBed } from '@angular/core/testing';

import { CombatantKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderList } from './order-list';

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

const toren = (over: object = {}) =>
  combatant({
    id: 't',
    label: 'Toren',
    kind: CombatantKind.PLAYER,
    characterId: 'toren-c',
    initiative: 9,
    armorClass: 18,
    hitPointsCurrent: 40,
    hitPointsMax: 44,
    canCorrectInitiative: true,
    ...over,
  });
const goblin = combatant({
  id: 'g',
  label: 'Goblin 1',
  initiative: 18,
  canCorrectInitiative: true,
});

function setup(me = toren(), id = 't') {
  const fixture = TestBed.createComponent(OrderList);
  const show = (who: ReturnType<typeof toren>) =>
    fixture.componentRef.setInput(
      'encounter',
      encounter({ currentCombatantId: 'g', combatants: [goblin, who] }),
    );
  show(me);
  fixture.componentRef.setInput('campaignId', 'camp');
  const asked: string[] = [];
  const back: string[] = [];
  fixture.componentInstance.correctInitiative.subscribe((x) => asked.push(x));
  fixture.componentInstance.takeBackCorrection.subscribe((x) => back.push(x));
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  document.body.appendChild(el);
  const row = () => el.querySelector<HTMLElement>(`[data-combatant="${id}"]`)!;
  row().querySelector<HTMLButtonElement>('.row__head')!.click();
  fixture.detectChanges();
  const button = (text: string) =>
    [...row().querySelectorAll('button')].find((b) => plain(b.textContent).includes(text));
  return { fixture, el, row, button, show, asked, back };
}

afterEach(() => document.body.replaceChildren());

describe('OrderList, correcting an initiative', () => {
  it("has the text action on the row's last line, beside the bell, outside the three buttons", () => {
    const { row, button, asked } = setup();
    const foot = row().querySelector('app-row-foot')!;
    const fix = button('Corrigir iniciativa')!;
    expect(foot.contains(fix)).toBe(true);
    expect(foot.querySelector('app-nudge-button')).not.toBeNull();
    expect(row().querySelector('.row__actions app-nudge-button')).toBeNull();
    expect(fix.getAttribute('aria-label')).toBe('Corrigir iniciativa de Toren');
    expect(row().querySelector('.row__open')!.lastElementChild).toBe(foot);
    fix.click();
    expect(asked).toEqual(['t']);
  });

  it('gives a creature its article', () => {
    const { button } = setup(toren(), 'g');
    expect(button('Corrigir iniciativa')!.getAttribute('aria-label')).toBe(
      'Corrigir iniciativa do Goblin 1',
    );
  });

  it('has no action where the server says none', () => {
    const { button } = setup(toren({ canCorrectInitiative: false }));
    expect(button('Corrigir iniciativa')).toBeUndefined();
  });

  it('shows the correction that waits: two buttons, the second line and the description', () => {
    const { row, button, asked, back } = setup(
      toren({ initiativeNext: 19, initiativeNextRound: 3 }),
    );
    expect(button('Corrigir iniciativa')).toBeUndefined();
    const change = button('Mudar a correção')!;
    const drop = button('Desistir da correção')!;
    expect(change.getAttribute('aria-label')).toBe('Mudar a correção da iniciativa de Toren');
    expect(drop.getAttribute('aria-label')).toBe('Desistir da correção da iniciativa de Toren');
    const later = row().querySelector('.row__later')!;
    expect(plain(later.textContent)).toBe('schedule19 na rodada 3');
    expect(row().querySelector('.row__ready')).toBeNull();
    expect(row().querySelector('[id="rowsay-t"]')!.textContent).toMatch(
      /iniciativa 19 a partir da rodada 3$/,
    );
    change.click();
    drop.click();
    expect(asked).toEqual(['t']);
    expect(back).toEqual(['t']);
  });

  it('leaves the focus alone when a refused take back is applied by the round later', async () => {
    const { fixture, button, show } = setup(toren({ initiativeNext: 19, initiativeNextRound: 3 }));
    const settle = async (busy: boolean) => {
      fixture.componentRef.setInput('busy', busy);
      fixture.detectChanges();
      await fixture.whenStable();
    };
    const drop = button('Desistir da correção')!;
    drop.click();
    await settle(true);
    await settle(false);
    drop.blur();
    show(toren({ initiative: 19 }));
    await settle(false);
    expect(document.activeElement).toBe(document.body);
  });

  it('puts the focus on "Corrigir iniciativa" once the correction is taken back', async () => {
    const { fixture, button, show } = setup(toren({ initiativeNext: 19, initiativeNextRound: 3 }));
    const drop = button('Desistir da correção')!;
    drop.focus();
    drop.click();
    show(toren());
    fixture.detectChanges();
    await fixture.whenStable();
    expect(document.activeElement).toBe(button('Corrigir iniciativa'));
  });
});
