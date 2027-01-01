// A defeated member that left the shared turn does not take the box of the turn apart (MR-013).
import { TestBed } from '@angular/core/testing';
import type { Type } from '@angular/core';

import { CombatantKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderList } from '../order-list/order-list';
import { OrderColumn } from '../turn-panel/order-column';
import { OrderStrip } from '../turn-panel/order-strip';

const P = CombatantKind.PLAYER;
const fight = encounter({
  turnGroupIds: ['b', 't'],
  currentCombatantId: 'b',
  combatants: [
    combatant({ id: 'b', label: 'Brisa', kind: P, initiative: 19 }),
    combatant({ id: 'c', label: 'Capitão Goblin', initiative: 19, defeated: true }),
    combatant({ id: 't', label: 'Toren', kind: P, initiative: 19 }),
  ],
});

describe('the order of a shared turn with a defeated member', () => {
  const views: [string, Type<unknown>][] = [
    ['the strip', OrderStrip],
    ['the column', OrderColumn],
    ["the master's list", OrderList],
  ];
  for (const [name, view] of views) {
    it(`marks the box on turn in ${name}`, () => {
      const fixture = TestBed.createComponent(view);
      fixture.componentRef.setInput('encounter', fight);
      fixture.detectChanges();
      const box = (fixture.nativeElement as HTMLElement).querySelector('.box--turn');
      expect(box?.getAttribute('aria-label')).toBe('Turno conjunto: Brisa e Toren, iniciativa 19');
    });
  }
});
