import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { signal } from '@angular/core';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackRollSchema,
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
import { settle } from '../../../../../test-settle';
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
    duplicates: 0,
    ...over,
  }) as unknown as TargetInReach;

function setup(opened = 'g') {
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
  const attacksLeft = signal(2);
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
    target: opened,
    attacksLeft: 2,
    attacksPerAction: 2,
    live: () => ({
      targets: list(),
      distances: [],
      attacksLeft: attacksLeft(),
      attacksPerAction: 2,
    }),
    reading: () => reading(),
  };
  const api = { rollAttack: vi.fn((): Promise<unknown> => new Promise(() => {})) };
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
  /** Types the d20 and presses "Confirmar". */
  const confirm = async (face: number) => {
    for (const input of inputs()) {
      input.value = String(face);
      input.dispatchEvent(new Event('input'));
    }
    await draw();
    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent!.includes('Confirmar'))!
      .click();
    await settle(fixture, 2);
  };
  return { fixture, el, list, reading, attacksLeft, state, api, draw, confirm };
}

describe('AttackSheet: an open sheet follows the turn’s options', () => {
  // jsdom has no scrollTo: the sheet scrolls a refusal into view.
  const scrollTo = Element.prototype.scrollTo;
  beforeEach(() => (Element.prototype.scrollTo = () => undefined));
  afterEach(() => (Element.prototype.scrollTo = scrollTo));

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
    // The status element stands, silent, before the words: that is what a screen reader hears change.
    const status = t.el.querySelector('#attack-reading')!;
    expect(status.getAttribute('role')).toBe('status');
    expect(flat(status)).toBe('');
    t.reading.set(true);
    await t.draw();
    expect(flat(status)).toContain('Lendo as suas opções…');
    // It lies over the subtitle, which keeps its place: nothing is added above what can be pressed.
    expect(t.el.querySelector('.sheet__head #attack-reading')).toBe(status);
    expect(t.el.querySelector('.sheet__sub')!.classList).toContain('sheet__sub--under');
    await t.confirm(12);
    expect(t.api.rollAttack).not.toHaveBeenCalled();
    t.reading.set(false);
    await t.draw();
    expect(flat(status)).toBe('');
    expect(t.el.querySelector('.sheet__sub')!.classList).not.toContain('sheet__sub--under');
    await t.confirm(12);
    expect(t.api.rollAttack).toHaveBeenCalledTimes(1);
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

  it('goes back to the targets when it opens on one that is not offered', async () => {
    const t = setup('gone');
    await t.draw();
    expect(t.el.querySelector('.targets')).not.toBeNull();
    expect(flat(t.el.querySelector('[role="alert"]'))).toContain(
      'O alvo escolhido não pode mais ser atacado. Escolha outro.',
    );
  });

  it('keeps the counts of the roll it sent when its answer is lost and it is sent again', async () => {
    const t = setup();
    await t.draw();
    t.api.rollAttack.mockRejectedValueOnce(new ConnectError('down', Code.Unavailable));
    await t.confirm(3);
    // The server made it: the options read meanwhile count one attack less.
    t.attacksLeft.set(1);
    await t.draw();
    t.api.rollAttack.mockResolvedValueOnce({
      roll: create(AttackRollSchema, { attackerId: 't', targetId: 'g', attackKey: sword.key }),
      pending: undefined,
      encounter: t.state.encounter(),
    });
    await t.confirm(3);
    expect(t.api.rollAttack).toHaveBeenCalledTimes(2);
    expect(flat(t.el)).toContain('Você ainda tem 1 ataque desta ação.');
  });

  it('sends the same roll again while the options are read after its answer was lost', async () => {
    const t = setup();
    await t.draw();
    t.api.rollAttack.mockRejectedValueOnce(new ConnectError('down', Code.Unavailable));
    await t.confirm(3);
    t.reading.set(true);
    await t.draw();
    expect(flat(t.el.querySelector('#attack-reading'))).toBe('');
    await t.confirm(3);
    expect(t.api.rollAttack).toHaveBeenCalledTimes(2);
  });

  it('keeps the subtitle of the result through a read', async () => {
    const t = setup();
    await t.draw();
    t.api.rollAttack.mockResolvedValueOnce({
      roll: create(AttackRollSchema, { attackerId: 't', targetId: 'g', attackKey: sword.key }),
      pending: undefined,
      encounter: t.state.encounter(),
    });
    await t.confirm(3);
    t.reading.set(true);
    await t.draw();
    expect(flat(t.el.querySelector('#attack-reading'))).toBe('');
    expect(t.el.querySelector('.sheet__sub')!.classList).not.toContain('sheet__sub--under');
  });
});
