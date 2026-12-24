import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  type Attack,
  AttackSchema,
  DamageFigureKind,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

const first = { damage: '1d8+2' };
const sword = create(AttackSchema, {
  key: 'sword',
  namePt: 'Espada longa',
  attackBonus: 4,
  damage: '1d8+2',
  damageTypePt: 'cortante',
  rangeFt: 5,
  figures: [first, { kind: DamageFigureKind.TWO_HANDS, damage: '1d10+2' }],
  figureInForce: first,
});

function open(attack: Attack, over: Partial<AttackSheetData> = {}) {
  const rollAttack = vi.fn().mockRejectedValue(new Error('stop'));
  const state = new CombatState();
  state.apply(
    encounter({
      combatants: [combatant({ id: 'w', label: 'Wight' }), combatant({ id: 't', label: 'Tor' })],
    }),
  );
  const data = {
    campaignId: 'camp',
    encounterId: 'enc',
    attackerId: 'w',
    round: 1,
    attack,
    targets: [],
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state,
    master: true,
    ...over,
  } as AttackSheetData;
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({ rollAttack }) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  const sheet = fixture.componentInstance as unknown as {
    s: { targetId: { set(id: string): void }; stage: { set(v: string): void } };
    rollAttack(die: object): Promise<void>;
  };
  sheet.s.targetId.set('t');
  sheet.s.stage.set('roll');
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const chips = () =>
    Array.from(el.querySelectorAll<HTMLButtonElement>('app-attack-figure [role="radio"]'));
  return { fixture, el, sheet, chips, rollAttack };
}

describe('AttackSheet: the damage figure', () => {
  afterEach(() => TestBed.resetTestingModule());

  it("offers the master the grip on an attack outside the NPC's turn and sends it with the roll", async () => {
    const t = open(sword, { asReaction: true });
    expect(t.chips()).toHaveLength(2);
    t.chips()[1].click();
    t.fixture.detectChanges();
    await t.sheet.rollAttack({ inApp: true });
    expect(t.rollAttack.mock.calls[0][11]).toMatchObject({ figure: DamageFigureKind.TWO_HANDS });
  });

  it('shows nothing and sends nothing for an attack without figures (a player’s)', async () => {
    const t = open(create(AttackSchema, { key: 'sword', namePt: 'Espada', damage: '1d8' }), {
      master: false,
    });
    expect(t.chips()).toHaveLength(0);
    await t.sheet.rollAttack({ inApp: true });
    expect(t.rollAttack.mock.calls[0][11]).not.toHaveProperty('figure');
  });

  it('asks no die of a flat damage', () => {
    const t = open(sword);
    const s = t.fixture.componentInstance as unknown as {
      s: { pending: { set(v: unknown): void }; stage: { set(v: string): void } };
    };
    s.s.pending.set(
      create(PendingDamageSchema, {
        id: 'p',
        bonus: 1,
        damageTypePt: 'perfurante',
        status: PendingDamageStatus.AWAITING_ROLL,
      }),
    );
    s.s.stage.set('damage');
    t.fixture.detectChanges();
    expect(t.el.querySelector('app-roll-picker')).toBeNull();
    expect(t.el.textContent).toContain('Dano fixo de 1: não há dado para rolar.');
  });
});
