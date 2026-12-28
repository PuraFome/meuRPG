import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { signal } from '@angular/core';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantKind,
  CombatantSide,
  type TargetInReach,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { flat } from '../../../../core/creatures/creatures-testing';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

const sword = {
  key: 'attack:sword',
  namePt: 'Espada',
  attackBonus: 6,
  saveDc: 0,
  rangeFt: 5,
  longRangeFt: 0,
  damage: '1d8',
  damageTypePt: 'cortante',
  kind: 0,
} as unknown as Attack;

const goblin = (mode: RollMode, over: Partial<TargetInReach> = {}) =>
  ({
    combatantId: 'g',
    label: 'Goblin',
    distanceFt: 5,
    rollMode: mode,
    sources: [],
    longRange: false,
    ...over,
  }) as unknown as TargetInReach;

function setup() {
  const state = new CombatState();
  state.apply(
    encounter({
      currentCombatantId: 't',
      combatants: [
        combatant({
          id: 't',
          label: 'Toren',
          kind: CombatantKind.PLAYER,
          side: CombatantSide.PARTY,
          mine: true,
        }),
        combatant({ id: 'g', label: 'Goblin' }),
      ],
    }),
  );
  const list = signal([goblin(RollMode.NORMAL)]);
  const reading = signal(false);
  const data: AttackSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 't',
    round: 1,
    attack: sword,
    targets: list(),
    diceMode: DiceMode.PHYSICAL,
    preference: DicePreference.APP,
    state,
    target: 'g',
    live: () => ({ targets: list(), distances: [] }),
    reading: () => reading(),
  };
  const api = { rollAttack: vi.fn(() => new Promise(() => {})) };
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient(api) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const draw = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  const inputs = () => Array.from(el.querySelectorAll<HTMLInputElement>('input[inputmode]'));
  return { fixture, el, list, reading, api, draw, inputs };
}

describe('AttackSheet: an open sheet follows the turn’s options', () => {
  it('asks for the number of d20 of the square it is on now', async () => {
    const t = setup();
    await t.draw();
    expect(t.el.querySelector('app-multi-roll')).toBeNull();
    t.list.set([goblin(RollMode.DISADVANTAGE)]);
    await t.draw();
    expect(t.el.querySelector('app-multi-roll')).not.toBeNull();
  });

  it('says it is reading them and offers no roll meanwhile', async () => {
    const t = setup();
    t.reading.set(true);
    await t.draw();
    expect(flat(t.el.querySelector('#attack-reading'))).toContain('Lendo as suas opções…');
    for (const b of Array.from(t.el.querySelectorAll<HTMLButtonElement>('app-roll-picker button'))) {
      b.click();
    }
    expect(t.api.rollAttack).not.toHaveBeenCalled();
    t.reading.set(false);
    await t.draw();
    expect(t.el.querySelector('#attack-reading')).toBeNull();
  });

  it('goes back to the targets when the one picked is offered no more, and says so', async () => {
    const t = setup();
    await t.draw();
    t.list.set([goblin(RollMode.NORMAL, { combatantId: 'h', label: 'Hobgoblin' })]);
    await t.draw();
    expect(t.el.querySelector('.targets')).not.toBeNull();
    expect(flat(t.el.querySelector('[role="alert"]'))).toContain(
      'O alvo escolhido não pode mais ser atacado. Escolha outro.',
    );
  });
});
