import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import { CombatantState, TargetInReachSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { AimWords } from './aim-words';

describe('the words of an "Alvo" of the NPC card', () => {
  const cases: readonly (readonly [string, CombatantState, string])[] = [
    ['Brisa', CombatantState.DOWN, 'Brisa · Caída · a 3,0 m'],
    ['Toren', CombatantState.DYING, 'Toren · Morrendo · a 3,0 m'],
    ['Toren', CombatantState.STABLE, 'Toren · Estável · a 3,0 m'],
    ['Orc', CombatantState.HURT, 'Orc · a 3,0 m'],
    ['Orc', CombatantState.UNSPECIFIED, 'Orc · a 3,0 m'],
  ];
  it.each(cases)('%s in state %s', (label, state, want) => {
    const fixture = TestBed.createComponent(AimWords);
    fixture.componentRef.setInput('targets', [
      create(TargetInReachSchema, { combatantId: 'x', label, state, distanceFt: 10 }),
    ]);
    fixture.componentRef.setInput('who', 'x');
    fixture.detectChanges();
    const said = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(said.replace(/\s+/g, ' ').trim()).toBe(want);
  });
});
