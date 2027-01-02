import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantKind,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { damageIn, fakeLog, logEntry } from '../../../../core/combat/undone-testing';
import { textOf } from '../../../../core/format/text-testing';
import { AttackSheet } from './attack-sheet';
import { watchStanding } from '../../../../shared/sheet/turn-standing-testing';
import type { AttackSheetData } from './attack-sheet-types';

const sword = {
  key: 'attack:longsword',
  name: 'Longsword',
  namePt: 'Espada longa',
  attackBonus: 6,
  rangeFt: 5,
  damage: '1d8 + 3',
  damageTypePt: 'cortante',
  kind: 0,
} as unknown as Attack;

const toren = (over: object = {}) =>
  combatant({ id: 't', label: 'Toren', kind: CombatantKind.PLAYER, mine: true, ...over });
const goblin = combatant({ id: 'g', label: 'Goblin 1' });
const pending = create(PendingDamageSchema, {
  id: 'p',
  attackerId: 't',
  targetId: 'g',
  diceCount: 1,
  diceSides: 8,
  status: PendingDamageStatus.AWAITING_ROLL,
});

async function open(over: Partial<AttackSheetData> = {}, turn = 't', owed = pending) {
  const rollDamage = vi.fn(async (...args: unknown[]) => ({
    encounter: state.encounter(),
    pending: { ...owed, id: args[2] as string, status: PendingDamageStatus.APPLIED },
    cast: [],
  }));
  const state = new CombatState();
  let revision = 0;
  const listed = { now: [owed] };
  const fight = (self: object = {}, current = turn) =>
    state.apply(
      encounter({
        currentCombatantId: current,
        combatants: [goblin, toren(self)],
        revision: ++revision,
      }),
    );
  fight();
  const { log, tell } = fakeLog();
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 't',
    round: 2,
    attack: sword,
    targets: [],
    diceMode: DiceMode.APP,
    preference: DicePreference.APP,
    state,
    undo: { log, turnLeft: state.turnLeft },
    ...over,
  } as AttackSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      {
        provide: CombatClient,
        useValue: fakeCombatClient({
          turnOptions: async () => ({ pendingDamages: listed.now }),
          rollDamage,
        }),
      },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  const el = fixture.nativeElement as HTMLElement;
  const draw = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  await draw();
  const rollInApp = async () => {
    Array.from(el.querySelectorAll('button'))
      .find((b) => /Rolar .*no app/.test(textOf(b)))!
      .click();
    await draw();
  };
  return { el, draw, fight, listed, tell, rollDamage, rollInApp };
}

describe('AttackSheet: the master undoes', () => {
  const waiting = () =>
    open({ resume: { pending, targetLabel: 'Goblin 1' } as AttackSheetData['resume'] });
  const hit = (status: 'AWAITING_ROLL' | 'APPLIED') => logEntry('a', { damage: damageIn(status) });

  it('says the attack was undone in place of its steps, with one button', async () => {
    const s = await waiting();
    s.fight({ actionUsed: true });
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    s.fight();
    s.tell();
    await s.draw();
    expect(textOf(s.el)).toContain('O mestre desfez este ataque. Sua ação voltou.');
    expect(s.el.querySelector('.sheet__close')!.classList).toContain('sheet__gone');
    expect(s.el.querySelector('app-attack-steps')!.closest('[hidden]')).not.toBeNull();
    expect(textOf(s.el.querySelector('.sheet__done')!)).toBe('Voltar à sua vez');
  });

  it('asks for the damage again when the damage alone was undone', async () => {
    const s = await waiting();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    s.tell(hit('APPLIED'));
    await s.draw();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    await s.draw();
    expect(textOf(s.el)).toContain('O mestre desfez o dano. Role de novo.');
  });

  it('sends the second roll of the damage with a new key', async () => {
    const s = await waiting();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    await s.rollInApp();
    s.tell(hit('APPLIED'));
    await s.draw();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    await s.draw();
    await s.rollInApp();
    const keys = s.rollDamage.mock.calls.map((c) => c[4]);
    expect(keys).toHaveLength(2);
    expect(keys[1]).not.toBe(keys[0]);
  });

  it('says the turn went back when nothing was rolled, with "Fechar"', async () => {
    const standing = watchStanding();
    const s = await open();
    s.fight({}, 'g');
    await s.draw();
    expect(textOf(s.el)).toContain(
      'O mestre devolveu a vez para o Goblin 1. A sua vem em seguida.',
    );
    expect(textOf(s.el.querySelector('.sheet__done')!)).toBe('Fechar');
    // The words stay readable: no turn closes the sheet under them.
    expect(standing()).toBe('apart');
  });

  it('says the heal was undone when what waits again is a heal', async () => {
    const heal = { ...pending, healing: true };
    const s = await open(
      { resume: { pending: heal, targetLabel: 'Goblin 1' } as AttackSheetData['resume'] },
      't',
      heal,
    );
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    s.tell(hit('APPLIED'));
    await s.draw();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    await s.draw();
    expect(textOf(s.el)).toContain('O mestre desfez a cura. Role de novo.');
  });

  it('announces the damage undone alone and puts the focus on the button that rolls it', async () => {
    const s = await waiting();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    await s.rollInApp();
    s.tell(hit('APPLIED'));
    await s.draw();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    await s.draw();
    const status = [...s.el.querySelectorAll('[role=status]')].map((e) => textOf(e));
    expect(status.join(' ')).toContain('O mestre desfez o dano. Role de novo.');
    expect(document.activeElement).toBe(
      s.el.querySelector('app-attack-damage-step app-roll-picker button'),
    );
  });

  it('keeps to its own target: another creature attacked and undone says nothing', async () => {
    const s = await waiting();
    const other = logEntry('b', { targetId: 'g2', damage: damageIn('AWAITING_ROLL') });
    s.fight({ actionUsed: true });
    s.tell(other, hit('AWAITING_ROLL'));
    await s.draw();
    s.fight();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    expect(s.el.querySelector('[data-testid=sheet-undone]')).toBeNull();
  });

  it('closes with "Fechar" when the turn is not the reader\'s', async () => {
    const s = await open(
      { resume: { pending, targetLabel: 'Goblin 1' } as AttackSheetData['resume'] },
      'g',
    );
    s.fight({ reactionUsed: true });
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    s.fight();
    s.tell();
    await s.draw();
    expect(textOf(s.el.querySelector('.sheet__done')!)).toBe('Fechar');
  });

  it.each([
    ['rolled it', [{ ...pending, status: PendingDamageStatus.ROLLED }]],
    ['applied or discarded it', []],
  ])('waits past the turn for a damage only while it does: the master %s', async (_, after) => {
    const standing = watchStanding();
    const s = await open({
      resume: { pending, targetLabel: 'Goblin 1' } as AttackSheetData['resume'],
    });
    s.fight({}, 'g');
    await s.draw();
    expect(standing()).toBe('waits');

    s.listed.now = after;
    s.fight({}, 'g');
    await s.draw();

    expect(standing()).toBe('settled');
  });
  it('tells the turn where it stands: unsent, waiting for its damage, then with its result', async () => {
    const standing = watchStanding();
    await open();
    expect(standing()).toBe('unsent');
    TestBed.resetTestingModule();

    const later = await waiting();
    expect(standing()).toBe('waits');
    await later.rollInApp();
    expect(standing()).toBe('result');
  });
});
