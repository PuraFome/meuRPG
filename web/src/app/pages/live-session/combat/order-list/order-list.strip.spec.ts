import { TestBed } from '@angular/core/testing';

import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderList } from './order-list';

// The folded strip in a shared turn (#1907).
describe('OrderList: the strip in a shared turn', () => {
  it('marks each member whose part is open, and no one whose part ended', () => {
    const fixture = TestBed.createComponent(OrderList);
    const member = (id: string, label: string, turnPartEnded = false) =>
      combatant({ id, label, initiative: 14, turnPartEnded });
    fixture.componentRef.setInput(
      'encounter',
      encounter({
        combatants: [member('a', 'Ana'), member('b', 'Bia'), member('c', 'Caio', true)],
        currentCombatantId: 'a',
        turnGroupIds: ['a', 'b', 'c'],
      }),
    );
    fixture.componentRef.setInput('folded', true);
    fixture.detectChanges();
    const tokens = Array.from(
      (fixture.nativeElement as HTMLElement).querySelectorAll('.strip__token'),
    );
    expect(tokens.map((t) => t.getAttribute('aria-label')!.includes('é a vez'))).toEqual([
      true,
      true,
      false,
    ]);
  });
});
