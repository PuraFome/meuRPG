import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { vi } from 'vitest';

import { GetMoveOptionsResponseSchema, MoveMode } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { textOf } from '../../../core/combat/contest-testing';
import { CombatMasterPage, type CombatMasterPageReads } from './combat-master-page';

// The master's "Mover" page, acting for a character that walks and flies (#1229).

describe('CombatMasterPage: "A pé ou voando" on the "Mover" page of the character the master acts for', () => {
  it('shows the choice and asks for the other way', () => {
    const owl = combatant({ id: 'owl', label: 'Coruja', col: 1, row: 1, airborne: true });
    const e = encounter({ combatants: [owl], currentCombatantId: 'owl', turnGroupIds: ['owl'] });
    const setMover = vi.fn();
    const reads = {
      state: () => ({ moving: () => true, mapOpen: () => false }),
      acting: () => owl,
      image: () => ({ url: '/images/x', width: 2000, height: 1400 }),
      mapName: () => 'Cripta',
      sessionNumber: () => 1,
      layers: () => ({
        columns: 20,
        rows: 14,
        walls: [],
        terrain: [],
        half: [],
        threeQuarters: [],
      }),
      busy: () => false,
      moves: {
        release: { current: () => null, view: () => null },
        moveError: () => '',
        lockedDoor: () => false,
        options: {
          data: () => create(GetMoveOptionsResponseSchema, { movementLeftDft: 600 }),
          failed: () => false,
        },
        moverId: () => 'owl',
        jumps: () => undefined,
        ways: {
          ofMover: () => ({
            selected: MoveMode.FLY,
            walkDft: 50,
            flyDft: 600,
            takeOffBlocked: false,
          }),
          setMover,
        },
        canDisengage: () => false,
        dropStart: () => null,
      },
    } as unknown as CombatMasterPageReads;
    const fixture = TestBed.createComponent(CombatMasterPage);
    fixture.componentRef.setInput('reads', reads);
    fixture.componentRef.setInput('encounter', e);
    fixture.componentRef.setInput('layout', {});
    fixture.componentRef.setInput('mapTabs', {});
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const walk = Array.from(el.querySelectorAll('label')).find((l) =>
      textOf(l).includes('A pé · 1,5 m'),
    )!;
    walk.querySelector('input')!.click();
    expect(setMover).toHaveBeenCalledWith(MoveMode.WALK);
  });
});
