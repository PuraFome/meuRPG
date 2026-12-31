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

async function open(over: Partial<AttackSheetData> = {}) {
  const state = new CombatState();
  const fight = (self: object = {}, current = 't') =>
    state.apply(
      encounter({ currentCombatantId: current, combatants: [goblin, toren(self)], revision: 1 }),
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
    log,
    ...over,
  } as AttackSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      {
        provide: CombatClient,
        useValue: fakeCombatClient({ turnOptions: async () => ({ pendingDamages: [pending] }) }),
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
  return { el, draw, fight, tell };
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
    expect(s.el.querySelector('.sheet__close')).toBeNull();
    expect(s.el.querySelector('app-attack-steps')).toBeNull();
    expect(textOf(s.el.querySelector('.sheet__done')!)).toBe('Voltar à sua vez');
  });

  it('asks for the damage again when the damage alone was undone', async () => {
    const s = await waiting();
    s.tell(hit('APPLIED'));
    await s.draw();
    s.tell(hit('AWAITING_ROLL'));
    await s.draw();
    await s.draw();
    expect(textOf(s.el)).toContain('O mestre desfez o dano. Role de novo.');
  });

  it('says the turn went back when nothing was rolled, with "Fechar"', async () => {
    const s = await open();
    s.fight({}, 'g');
    await s.draw();
    expect(textOf(s.el)).toContain(
      'O mestre devolveu a vez para o Goblin 1. A sua vem em seguida.',
    );
    expect(textOf(s.el.querySelector('.sheet__done')!)).toBe('Fechar');
  });
});
