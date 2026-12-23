// "Gastar movimento" on a commanded creature (#874): the master reads its name, its owner's player reads "você".
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { EncounterMode } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { canhao, brasa, fight } from '../../../../core/combat/commanded-testing';
import { CombatClient } from '../../../../core/combat/combat-client';
import { CombatState } from '../../../../core/combat/combat-state';
import { flat } from '../../../../core/creatures/creatures-testing';
import { SpendSheet, type SpendSheetData } from './spend-sheet';

function sheet(master: boolean): string {
  const state = new CombatState();
  const walker = canhao({ speedDft: 150, movementLeftDft: 150 });
  state.apply(fight([brasa(), walker], { mode: EncounterMode.THEATRE }));
  const data: SpendSheetData = {
    campaignId: 'camp',
    encounterId: 'enc',
    combatantId: 'c',
    master,
    state,
  };
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: {} },
    ],
  });
  const fixture = TestBed.createComponent(SpendSheet);
  fixture.detectChanges();
  return flat(fixture.nativeElement as HTMLElement) ?? '';
}

describe('"Gastar movimento" on a commanded creature', () => {
  it('names the creature to the master, and says "você" nowhere', () => {
    const words = sheet(true);
    expect(words).toContain('O Canhão tem 4,5 m neste turno');
    expect(words).toContain('O app não confere o caminho nem o alcance.');
    expect(words).not.toMatch(/você/i);
  });

  it("keeps the player's words, those of any creature they move", () => {
    const words = sheet(false);
    expect(words).toContain('Você tem 4,5 m neste turno');
    expect(words).toContain('Combine com o mestre onde você ficou.');
  });
});
