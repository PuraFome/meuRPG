import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { SpellTargetsSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { ActionEconomy } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { CastSheet, type CastSheetData } from './cast-sheet';

const target = (combatantId: string, tooFar = false) => ({
  combatantId,
  label: combatantId,
  tooFar,
});

function open(targets: ReturnType<typeof target>[], over: Record<string, unknown> = {}) {
  TestBed.resetTestingModule();
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 's',
    round: 1,
    spellKey: 'spell:magic-missile',
    name: 'Mísseis Mágicos',
    level: 1,
    concentration: false,
    economy: ActionEconomy.ACTION,
    slots: [],
    usage: [],
    pact: null,
    targets: create(SpellTargetsSchema, {
      spellKey: 'spell:magic-missile',
      maxTargets: 3,
      darts: [{ slotLevel: 1, darts: 3 }],
      targets,
    }),
    shieldFree: null,
    shieldName: '',
    attackBonus: 0,
    master: true,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state: { encounter: signal(encounter({ combatants: [] })) },
    ...over,
  } as unknown as CastSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: CombatClient, useValue: {} },
      { provide: SpellCatalog, useValue: { details: () => Promise.resolve(null) } },
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: vi.fn() } },
    ],
  });
  const fixture = TestBed.createComponent(CastSheet);
  fixture.detectChanges();
  TestBed.tick();
  fixture.detectChanges();
  return [...(fixture.nativeElement as HTMLElement).querySelectorAll('.step__n')].map((n) =>
    n.textContent?.trim(),
  );
}

describe("CastSheet: the darts the master's sheet opens with", () => {
  it('gives them all to the only creature within the rules', () => {
    expect(open([target('perto'), target('longe', true)])).toEqual(['3', '0']);
  });

  it('places nothing when every row is warned', () => {
    expect(open([target('longe', true)])).toEqual(['0']);
    expect(open([target('longe', true), target('mais', true)])).toEqual(['0', '0']);
  });

  it('keeps the darts placed on the map, on a warned creature too', () => {
    expect(
      open([target('perto'), target('longe', true)], {
        preset: { chosen: [], dealt: new Map([['longe', 3]]) },
      }),
    ).toEqual(['0', '3']);
  });
});
