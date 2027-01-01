import { combatant, encounter } from '../../../core/combat/combat-testing';
import { mountCombatView } from './combat-view-testing';

// The focus the master's answered question leaves (#1905): on the order, never on a button that shows creatures.

describe('CombatView: the focus on the order', () => {
  it('skips the band of hidden creatures', async () => {
    const hidden = (id: string, label: string) => combatant({ id, label, hidden: true });
    const { fixture, view, el } = mountCombatView({
      master: true,
      enc: encounter({
        currentCombatantId: 'g1',
        combatants: [hidden('g1', 'Goblin 1'), hidden('g2', 'Goblin 2')],
      }),
    });
    await fixture.whenStable();
    expect(el.querySelector('app-order-list .mo-band button')).not.toBeNull();
    view.focusOrder();
    fixture.detectChanges();
    await fixture.whenStable();
    const on = document.activeElement!;
    expect(on.closest('app-order-list')).not.toBeNull();
    expect(on.closest('app-hidden-band')).toBeNull();
  });
});
