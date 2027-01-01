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
  const sent: { ids: readonly string[]; hidden: boolean }[] = [];
  fixture.componentInstance.band.subscribe((b) => sent.push(b));
  const el = fixture.nativeElement as HTMLElement;
  const click = (name: string) => {
    Array.from(document.querySelectorAll('button'))
      .find((b) => (b.getAttribute('aria-label') ?? flat(b)) === name)!
      .click();
    fixture.detectChanges();
  };
  return { el, sent, click, at };
}

const shown = goblins.map((g) => hidden(g.id, g.label, g.bestiaryCreatureKey, false));

describe('The band of hidden creatures', () => {
  it('shows from two hidden on, and reveals one kind with one tap', () => {
    const one = setup([goblins[0]]);
    expect(one.el.querySelector('.mo-band')).toBeNull();
    const two = setup(goblins);
    expect(flat(two.el.querySelector('.mo-band b'))).toBe('2 escondidos');
    two.click('Revelar os 2 escondidos aos jogadores');
    expect(two.sent).toEqual([{ ids: ['g1', 'g2'], hidden: false }]);
  });

  it('offers each kind of a mixed band, and hides again what it showed', () => {
    const { el, sent, click, at } = setup();
    click('Revelar aos jogadores');
    const items = Array.from(document.querySelectorAll('[mat-menu-item]')).map(flat);
    expect(items).toEqual(['Todos os escondidos 3', 'Goblin 1 e 2 2', 'Ogro 1']);
    (document.querySelectorAll('[mat-menu-item]')[1] as HTMLElement).click();
    expect(sent).toEqual([{ ids: ['g1', 'g2'], hidden: false }]);
    at([...shown, ogre]);
    expect(flat(el.querySelector('[role=status] .mo-shown b'))).toBe('Goblin 1 e 2 à vista');
    click('Esconder de novo Goblin 1 e 2');
    expect(sent[1]).toEqual({ ids: ['g1', 'g2'], hidden: true });
    at([...shown, ogre], 'g2');
    expect(el.querySelector('.mo-shown')).toBeNull();
  });
});
