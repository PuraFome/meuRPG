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
  type Combatant,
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
import { readingOptionsOf } from '../combat-sheets-context';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

const TURN_PASSED = 'A vez passou. Feche a folha e abra de novo.';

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

function setup(
  opened = 'g',
  over: (list: () => TargetInReach[]) => Partial<AttackSheetData> = () => ({}),
) {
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
    reading: () => (reading() ? 'Lendo as suas opções…' : ''),
    ...over(list),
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
  const radio = (word: string) =>
    Array.from(el.querySelectorAll<HTMLLabelElement>('.radio'))
      .find((l) => l.textContent!.includes(word))!
      .querySelector('input')!;
  return { fixture, el, list, reading, attacksLeft, state, api, draw, confirm, inputs, radio };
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

  it('sends another die as another roll after a lost answer', async () => {
    const t = setup();
    await t.draw();
    t.api.rollAttack.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    await t.confirm(3);
    await t.confirm(4);
    const [first, other] = t.api.rollAttack.mock.calls as unknown[][];
    expect(other[5]).not.toEqual(first[5]);
    expect(other[6]).not.toBe(first[6]);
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

  it('keeps the typed d20 through a read', async () => {
    const t = setup();
    await t.draw();
    t.inputs()[0].value = '17';
    t.inputs()[0].dispatchEvent(new Event('input'));
    t.reading.set(true);
    await t.draw();
    t.list.set([goblin(RollMode.NORMAL)]);
    t.reading.set(false);
    await t.draw();
    expect(t.inputs()[0].value).toBe('17');
  });

  it('keeps the mode asked for, with its reason, through a read', async () => {
    const t = setup();
    await t.draw();
    t.radio('Desvantagem').click();
    await t.draw();
    const reason = () => t.el.querySelector<HTMLInputElement>('.reason__field')!;
    reason().value = 'está escuro';
    reason().dispatchEvent(new Event('input'));
    t.reading.set(true);
    await t.draw();
    t.list.set([goblin(RollMode.NORMAL)]);
    t.reading.set(false);
    await t.draw();
    expect(t.radio('Desvantagem').checked).toBe(true);
    expect(reason().value).toBe('está escuro');
  });

  it('waits after "Levantar-se" for an attack opened at once, and rolls by the new options', async () => {
    const t = setup();
    // Opened on the options of a creature still prone, with the read of the stand-up on its way.
    t.list.set([goblin(RollMode.DISADVANTAGE)]);
    t.reading.set(true);
    await t.draw();
    expect(t.inputs()).toHaveLength(2);
    await t.confirm(12);
    expect(t.api.rollAttack).not.toHaveBeenCalled();
    t.list.set([goblin(RollMode.NORMAL)]);
    t.reading.set(false);
    await t.draw();
    expect(t.inputs()).toHaveLength(1);
    await t.confirm(12);
    expect(t.api.rollAttack).toHaveBeenCalledTimes(1);
  });

  it('says the turn went on when the master acts for a character and it did, and follows it back', async () => {
    const subject = signal<Combatant | null>(combatant({ id: 't', label: 'Toren' }));
    const t = setup('g', (list) => {
      const ctx = {
        own: () => null,
        subject,
        isMaster: () => true,
        options: () => null,
        creatureOptions: () => new Map(),
        optionsSettling: () => false,
      };
      return {
        live: () => ({ targets: list(), distances: [], attacksLeft: 2, attacksPerAction: 2 }),
        reading: readingOptionsOf(ctx, 't', false),
      };
    });
    await t.draw();
    subject.set(combatant({ id: 'g', label: 'Goblin' }));
    await t.draw();
    expect(flat(t.el.querySelector('#attack-reading'))).toContain(TURN_PASSED);
    expect(flat(t.el)).not.toContain('Lendo as suas opções…');
    await t.confirm(12);
    expect(t.api.rollAttack).not.toHaveBeenCalled();
    subject.set(combatant({ id: 't', label: 'Toren' }));
    await t.draw();
    expect(flat(t.el.querySelector('#attack-reading'))).toBe('');
    await t.confirm(12);
    expect(t.api.rollAttack).toHaveBeenCalledTimes(1);
  });
});
