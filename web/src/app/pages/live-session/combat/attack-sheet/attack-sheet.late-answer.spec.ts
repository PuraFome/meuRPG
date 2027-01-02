// A roll whose answer arrives after its fight is over does nothing on the page (#2012).
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialog, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';
import { NEVER } from 'rxjs';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackOutcome,
  AttackRollSchema,
  CombatantKind,
  CombatantSide,
  EncounterMode,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { RollAnimator } from '../../../../shared/roll-overlay/roll-animator';
import { FightSheets, playerTurn } from '../../../../shared/sheet/fight-sheets';
import { nextTurn, settle } from '../../../../../test-settle';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  mine: true,
});
const cap = combatant({ id: 'cap', label: 'Capitão Goblin' });
const longsword = {
  key: 'attack:longsword',
  name: 'Longsword',
  namePt: 'Espada longa',
  attackBonus: 6,
  saveDc: 0,
  rangeFt: 5,
  longRangeFt: 0,
  damage: '1d8 + 3',
  damageTypePt: 'cortante',
  kind: 0,
} as unknown as Attack;
const fight = (id: string, current = 't', round = 2) =>
  encounter({
    id,
    mode: EncounterMode.THEATRE,
    round,
    currentCombatantId: current,
    combatants: [toren, cap],
  });
const rolled = () => ({
  encounter: fight('enc'),
  roll: create(AttackRollSchema, {
    d20: { diceSides: 20, faces: [12], modifier: 6, total: 18, diceCount: 1 },
    outcome: AttackOutcome.MISS,
  }),
  pending: undefined,
});

/** The attack sheet of the fight "enc", its roll in the air. */
async function inTheAir() {
  let answer: (value: unknown) => void = () => undefined;
  const state = new CombatState();
  state.apply(fight('enc'));
  const data: AttackSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 't',
    round: 1,
    attack: longsword,
    targets: [create(TargetInReachSchema, { combatantId: 'cap', label: 'Capitão Goblin' })],
    target: 'cap',
    diceMode: DiceMode.APP,
    preference: DicePreference.APP,
    state,
  };
  const closed = vi.fn();
  const ref = { close: closed, afterClosed: () => NEVER };
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: ref },
      { provide: MatDialog, useValue: { open: () => ref } },
      {
        provide: CombatClient,
        useValue: fakeCombatClient({ rollAttack: () => new Promise((done) => (answer = done)) }),
      },
    ],
  });
  const fights = TestBed.inject(FightSheets);
  fights.show('enc');
  fights.dialog.open(AttackSheet);
  const play = vi.spyOn(TestBed.inject(RollAnimator), 'play');
  const fixture = TestBed.createComponent(AttackSheet);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  Array.from(el.querySelectorAll('button'))
    .find((b) => (b.textContent ?? '').includes('Rolar no app'))!
    .click();
  await nextTurn();
  const arrive = async () => {
    answer(rolled());
    await nextTurn();
    await settle(fixture);
  };
  const turnTo = async (current: string, round = 2) => {
    fights.show('enc', playerTurn(fight('enc', current, round)));
    await settle(fixture);
  };
  return { state, fights, play, arrive, turnTo, closed, el };
}

describe('AttackSheet: the answer of a roll', () => {
  it('tumbles the dice in its own fight', async () => {
    const m = await inTheAir();
    await m.arrive();
    expect(m.play).toHaveBeenCalledTimes(1);
  });

  it('does nothing once another fight is on screen: no dice, and the fight stays', async () => {
    const m = await inTheAir();
    m.fights.show('');
    m.state.applyRead(m.state.beginRead(), fight('fight-2'));
    m.fights.show('fight-2');
    await m.arrive();
    expect(m.play).not.toHaveBeenCalled();
    expect(m.state.encounter()?.id).toBe('fight-2');
  });
});

describe('AttackSheet: a miss answered after its turn passed', () => {
  it('is still there to read, and goes when the next turn passes', async () => {
    const m = await inTheAir();
    await m.turnTo('t');
    await m.turnTo('cap');
    await m.arrive();
    expect(m.closed).not.toHaveBeenCalled();
    expect(m.el.textContent).toContain('Errou');

    await m.turnTo('t', 3);
    expect(m.closed).toHaveBeenCalledTimes(1);
  });
});
