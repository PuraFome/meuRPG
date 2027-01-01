import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  GetMoveOptionsResponseSchema,
  ReachableSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { JumpLimitsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { type DoorKind, NO_LAYERS } from '../../../../core/maps/layers';
import { MovePage } from './move-page';

const HINT = 'Porta fechada: ande até ela para abrir.';

const brisa = combatant({
  id: 'brisa',
  label: 'Brisa',
  kind: CombatantKind.PLAYER,
  mine: true,
  col: 2,
  row: 2,
  speedDft: 300,
  movementLeftDft: 300,
});

function setup(
  over: { readOnly?: boolean; isMaster?: boolean; state?: DoorKind; door?: number } = {},
) {
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  ref.setInput(
    'encounter',
    encounter({
      gridColumns: 10,
      gridRows: 8,
      combatants: [brisa],
      currentCombatantId: 'brisa',
      turnGroupIds: ['brisa'],
    }),
  );
  ref.setInput('image', { url: '/images/x', width: 1000, height: 800 });
  ref.setInput('readOnly', over.readOnly ?? false);
  ref.setInput('isMaster', over.isMaster ?? false);
  ref.setInput('layers', {
    ...NO_LAYERS,
    doors: [{ col: over.door ?? 5, row: 2, state: over.state ?? 2, axis: 'v' }],
  });
  ref.setInput(
    'options',
    create(GetMoveOptionsResponseSchema, {
      movementLeftDft: 300,
      reachable: [create(ReachableSquareSchema, { col: 5, row: 2, costDft: 150 })],
    }),
  );
  ref.setInput('jumps', create(JumpLimitsSchema, { longRunningDft: 150, highRunningDft: 60 }));
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const says = () => (el.textContent ?? '').includes(HINT);
  return { fixture, el, says };
}

describe('MovePage, "Mover": a closed door within reach', () => {
  it('says to walk to it', () => {
    expect(setup().says()).toBe(true);
  });

  it('says nothing of a door that is not within reach, open or a grade', () => {
    expect(setup({ door: 8 }).says()).toBe(false);
    expect(setup({ state: 1 }).says()).toBe(false);
    expect(setup({ state: 4 }).says()).toBe(false);
  });

  it('says nothing on "Ver mapa" or on the master\'s pages', () => {
    expect(setup({ readOnly: true }).says()).toBe(false);
    expect(setup({ isMaster: true }).says()).toBe(false);
  });

  it('says nothing while a jump is being chosen', () => {
    const { fixture, el, says } = setup();
    Array.from(el.querySelectorAll<HTMLInputElement>('input, button'))
      .find((c) => (c.closest('label') ?? c).textContent?.includes('Saltar'))!
      .click();
    fixture.detectChanges();
    expect(el.querySelector('h1')!.textContent).toContain('Saltar Brisa');
    expect(says()).toBe(false);
  });
});
