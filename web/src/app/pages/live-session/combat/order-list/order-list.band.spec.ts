import { TestBed } from '@angular/core/testing';

import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { flat } from '../../../../core/creatures/creatures-testing';
import { OrderList } from './order-list';

// The band of hidden creatures over the order, and its menu (#1905).

const hidden = (id: string, label: string, key: string, hidden = true) =>
  combatant({ id, label, bestiaryCreatureKey: key, hidden });
const goblins = [
  hidden('g1', 'Goblin 1', 'monster:goblin'),
  hidden('g2', 'Goblin 2', 'monster:goblin'),
];
const ogre = hidden('o', 'Ogro', 'monster:ogre');

function setup(rows = [...goblins, ogre]) {
  const fixture = TestBed.createComponent(OrderList);
  const at = (combatants = rows, currentCombatantId = 'g1') => {
    fixture.componentRef.setInput('encounter', encounter({ combatants, currentCombatantId }));
    fixture.detectChanges();
  };
  at();
  const sent: unknown[] = [];
  fixture.componentInstance.band.subscribe((b) => sent.push(b));
  const el = fixture.nativeElement as HTMLElement;
  const click = (name: string) => {
    Array.from(document.querySelectorAll('button'))
      .find((b) => (b.getAttribute('aria-label') ?? flat(b)) === name)!
      .click();
    fixture.detectChanges();
  };
  const tap = (name: string, detail: number) => {
    Array.from(el.querySelectorAll('button'))
      .find((b) => (b.getAttribute('aria-label') ?? flat(b)) === name)!
      .dispatchEvent(new MouseEvent('click', { detail, bubbles: true, cancelable: true }));
    fixture.detectChanges();
  };
  return { el, sent, click, tap, at, fixture };
}

const shown = goblins.map((g) => hidden(g.id, g.label, g.bestiaryCreatureKey, false));

describe('The band of hidden creatures', () => {
  it('shows from two hidden on, and reveals one kind with one tap', () => {
    const one = setup([goblins[0]]);
    expect(one.el.querySelector('.mo-band')).toBeNull();
    const two = setup(goblins);
    expect(flat(two.el.querySelector('.mo-band b'))).toBe('2 escondidos');
    two.click('Revelar os 2 escondidos aos jogadores');
    expect(two.sent).toEqual([{ id: ['g1', 'g2'], hidden: false }]);
  });

  it('offers each kind of a mixed band, and hides again what it showed', () => {
    const { el, sent, click, at } = setup();
    click('Revelar aos jogadores');
    const items = Array.from(document.querySelectorAll('[mat-menu-item]')).map(flat);
    expect(items).toEqual(['Todos os escondidos 3', 'Goblin 1 e 2 2', 'Ogro']);
    (document.querySelectorAll('[mat-menu-item]')[1] as HTMLElement).click();
    expect(sent).toEqual([{ id: ['g1', 'g2'], hidden: false }]);
    at([...shown, ogre]);
    expect(flat(el.querySelector('[role=status] .mo-shown b'))).toBe('Goblin 1 e 2 à vista');
    click('Esconder de novo Goblin 1 e 2');
    expect(sent[1]).toEqual({ id: ['g1', 'g2'], hidden: true });
    at([...shown, ogre], 'g2');
    expect(el.querySelector('.mo-shown')).toBeNull();
  });
});

const REVEAL_TWO = 'Revelar os 2 escondidos aos jogadores';
const HIDE_TWO = 'Esconder de novo Goblin 1 e 2';

describe('The band of hidden creatures, under the hand', () => {
  it('ignores the second tap of a double tap, on "Revelar" and on "Esconder"', () => {
    const { sent, tap, at } = setup(goblins);
    tap(REVEAL_TWO, 1);
    at(shown);
    tap(HIDE_TWO, 2);
    expect(sent).toHaveLength(1);
    tap(HIDE_TWO, 1);
    at(goblins);
    tap(REVEAL_TWO, 2);
    expect(sent).toHaveLength(2);
    tap(REVEAL_TWO, 1);
    expect(sent).toHaveLength(3);
  });

  it('hides again only who is still in the fight, and names only them', () => {
    const { el, sent, click, at } = setup();
    click('Revelar aos jogadores');
    (document.querySelectorAll('[mat-menu-item]')[1] as HTMLElement).click();
    at([shown[0], ogre]);
    expect(flat(el.querySelector('.mo-shown b'))).toBe('Goblin 1 à vista');
    click('Esconder de novo Goblin 1');
    expect(sent[1]).toEqual({ id: ['g1'], hidden: true });
  });

  it('keeps the line while the order is folded to its strip', () => {
    const { el, click, at, fixture } = setup(goblins);
    fixture.componentRef.setInput('foldable', true);
    click(REVEAL_TWO);
    at(shown);
    click('Recolher a ordem de iniciativa');
    click('Abrir a ordem de iniciativa');
    expect(flat(el.querySelector('.mo-shown b'))).toBe('Goblin 1 e 2 à vista');
  });

  it('takes no room of its own with nothing to say', () => {
    const band = (el: HTMLElement) => el.querySelector('app-hidden-band')!.classList;
    expect(band(setup([goblins[0]]).el).contains('idle')).toBe(true);
    const two = setup(goblins);
    expect(band(two.el).contains('idle')).toBe(false);
    two.click(REVEAL_TWO);
    two.at(shown);
    expect(band(two.el).contains('idle')).toBe(false);
  });

  it('moves the focus to the line that takes the button’s place, and back', async () => {
    const { el, at, click, fixture } = setup(goblins);
    const press = async (name: string, next: typeof goblins) => {
      el.querySelector<HTMLElement>(`[aria-label="${name}"]`)!.focus();
      click(name);
      at(next);
      await fixture.whenStable();
    };
    await press(REVEAL_TWO, shown);
    expect(document.activeElement).toBe(el.querySelector('.mo-shown'));
    await press(HIDE_TWO, goblins);
    expect(document.activeElement).toBe(el.querySelector('.mo-band'));
  });

  it('moves the focus to "Ordem" when nothing takes the button’s place', async () => {
    const { el, at, click, fixture } = setup(goblins);
    el.querySelector<HTMLElement>(`[aria-label="${REVEAL_TWO}"]`)!.focus();
    click(REVEAL_TWO);
    at([goblins[0]]);
    await fixture.whenStable();
    expect(document.activeElement).toBe(el.querySelector('.order__title'));
  });

  it('says nothing is shown when the reveal is refused', () => {
    const { el, click, fixture } = setup(goblins);
    click(REVEAL_TWO);
    fixture.componentRef.setInput('busy', true);
    fixture.detectChanges();
    fixture.componentRef.setInput('busy', false);
    fixture.detectChanges();
    expect(el.querySelector('.mo-shown')).toBeNull();
    expect(el.querySelector('.mo-band')).not.toBeNull();
  });
});
