import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CoverDegree,
  CoverSource,
  type SpellTargets,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { ActionEconomy, SpellAttackType } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { flat } from '../../../../core/creatures/creatures-testing';
import { CastSheet, type CastSheetData } from './cast-sheet';

const list = (over: object = {}) =>
  ({
    spellKey: 'spell:fire-bolt',
    targets: [
      {
        combatantId: 'g',
        label: 'Goblin',
        state: 1,
        cover: CoverDegree.NONE,
        coverSource: CoverSource.UNSPECIFIED,
        tooFar: false,
        untargetable: false,
        distanceFt: 30,
        rollMode: RollMode.NORMAL,
        sources: [],
        ...over,
      },
    ],
    maxTargets: 1,
    darts: [],
    weaponBonuses: [],
    distances: [],
  }) as unknown as SpellTargets;

async function open() {
  const live = signal(list());
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 'c',
    round: 1,
    spellKey: 'spell:fire-bolt',
    name: 'Raio de Fogo',
    level: 0,
    cantripDice: '1d10',
    economy: ActionEconomy.ACTION,
    slots: [],
    usage: [],
    pact: null,
    targets: live(),
    liveTargets: () => live(),
    reading: () => false,
    shieldFree: null,
    attackBonus: 6,
    diceMode: DiceMode.PHYSICAL,
    preference: DicePreference.APP,
    state: {
      encounter: signal(encounter({ combatants: [combatant({ id: 'c', label: 'Mago' })] })),
      apply: vi.fn(),
    },
  } as unknown as CastSheetData;
  const bolt = {
    spell: { level: 0 },
    attackType: SpellAttackType.RANGED,
    healBySlotLevel: {},
    damage: [],
    higherLevel: [],
  };
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({}) },
      { provide: SpellCatalog, useValue: { details: () => Promise.resolve(bolt) } },
    ],
  });
  const fixture = TestBed.createComponent(CastSheet);
  const el = fixture.nativeElement as HTMLElement;
  const draw = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  await draw();
  const radio = () => el.querySelector<HTMLInputElement>('app-cast-targets input')!;
  radio().click();
  await draw();
  const set = async (over: object) => {
    live.set(list(over));
    await draw();
  };
  const row = () => flat(el.querySelector('app-cast-targets .target'));
  return { el, set, radio, row };
}

describe('CastSheet: an open sheet follows the turn’s options', () => {
  it('follows the roll mode of the target', async () => {
    const t = await open();
    await t.set({
      rollMode: RollMode.ADVANTAGE,
      sources: [{ effect: RollMode.ADVANTAGE, textPt: 'Alvo Derrubado a 1,5 m: vantagem' }],
    });
    expect(flat(t.el)).toContain('Alvo Derrubado a 1,5 m: vantagem');
  });

  it("follows the target's distance", async () => {
    const t = await open();
    expect(t.row()).toContain('9,0 m');
    await t.set({ distanceFt: 60 });
    expect(t.row()).toContain('18,0 m');
  });

  it('blocks the row of a target that is out of reach now, and drops the pick', async () => {
    const t = await open();
    await t.set({ distanceFt: 600, tooFar: true });
    expect(t.radio().disabled).toBe(true);
    expect(t.radio().checked).toBe(false);
  });
});
