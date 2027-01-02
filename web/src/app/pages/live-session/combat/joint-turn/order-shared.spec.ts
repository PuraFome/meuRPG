// A player's order boxes a shared turn before it runs, from the groups the server tells (RN-20).
import { TestBed } from '@angular/core/testing';
import type { Type } from '@angular/core';

import { CombatantKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderColumn } from '../turn-panel/order-column';
import { OrderStrip } from '../turn-panel/order-strip';

const fight = encounter({
  turnGroupIds: ['g'],
  currentCombatantId: 'g',
  sharedTurnGroups: [{ combatantIds: ['b', 'c'] }] as never,
  combatants: [
    combatant({ id: 'g', label: 'Goblin 1' }),
    combatant({ id: 'b', label: 'Brisa', kind: CombatantKind.PLAYER, initiative: 19 }),
    combatant({ id: 'c', label: 'Capitão Goblin' }),
  ],
});

describe('the order of a shared turn that does not run yet', () => {
  const views: [string, Type<unknown>][] = [
    ['the strip', OrderStrip],
    ['the column', OrderColumn],
  ];
  for (const [name, view] of views) {
    it(`is a box in ${name}, not on turn`, () => {
      const fixture = TestBed.createComponent(view);
      fixture.componentRef.setInput('encounter', fight);
      fixture.detectChanges();
      const box = (fixture.nativeElement as HTMLElement).querySelector('.box');
      expect(box?.getAttribute('aria-label')).toBe(
        'Turno conjunto: Brisa e Capitão Goblin, iniciativa 19',
      );
      expect(box?.classList).not.toContain('box--turn');
    });
  }
});
