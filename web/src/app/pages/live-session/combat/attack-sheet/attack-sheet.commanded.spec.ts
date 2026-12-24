// What the attack sheet of a commanded creature says was spent (#874): the owner's bonus action by the first order, nothing
// more by a later one, and never the creature's action as the owner's.
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import type {
  GetTurnOptionsResponse,
  PendingDamage,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { brasa, canhao, fight, goblin } from '../../../../core/combat/commanded-testing';
import { flat } from '../../../../core/creatures/creatures-testing';
import { AttackSheet } from './attack-sheet';
import { attackSheetData, type AttackSheetRequest } from './attack-sheet-data';

interface Situation {
  readonly master?: boolean;
  /** The creature already had its order this turn (it walked, or attacked). */
  readonly commanded?: boolean;
  readonly bonusUsed?: boolean;
  readonly attacks?: number;
  readonly resumed?: boolean;
}

function open(s: Situation = {}) {
  const nadia = brasa({ label: 'Nádia', bonusActionUsed: !!s.bonusUsed || !!s.commanded });
  const walker = canhao({ commanded: !!s.commanded });
  const state = new CombatState();
  const enc = fight([nadia, walker, goblin()]);
  state.apply(enc);
  const attacks = s.attacks ?? 1;
  const pending = { id: 'p', targetId: 'g', attackKey: 'x#tiro' } as unknown as PendingDamage;
  const request: AttackSheetRequest = {
    key: 'x#tiro',
    campaignId: 'camp',
    encounter: enc,
    attacker: walker,
    options: {
      options: create(TurnOptionsSchema, {
        attacks: [{ attack: { key: 'x#tiro', namePt: 'Tiro' } }],
        economy: { attacksLeft: attacks, attacksPerAction: attacks },
      }),
      attackTargets: [],
      pendingDamages: [],
    } as unknown as GetTurnOptionsResponse,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state,
    master: !!s.master,
    asReaction: false,
    useExtraAction: false,
    catchWindowId: '',
    ...(s.resumed ? { resume: pending } : {}),
    onHeld: () => undefined,
  };
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: attackSheetData(request) },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({}) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  fixture.detectChanges();
  const text = () => flat(fixture.nativeElement as HTMLElement) ?? '';
  const finish = () => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    (fixture.componentInstance as any).s.stage.set('done');
    fixture.detectChanges();
    return text();
  };
  /** The combat read again: the server now says the creature had its order. */
  const reread = () => {
    state.apply(
      fight([brasa({ label: 'Nádia', bonusActionUsed: true }), canhao({ commanded: true })], {
        revision: 9,
      }),
    );
    fixture.detectChanges();
  };
  return { fixture, text, finish, reread };
}

describe('AttackSheet: what a commanded creature spent', () => {
  it("says the first attack spent the owner's bonus action", () => {
    const t = open();
    expect(t.text()).toContain('Ação bônus · ');
    const done = t.finish();
    expect(done).toContain('Sua ação bônus foi gasta no Canhão.');
    expect(done).not.toContain('Sua ação foi usada.');
  });

  it('names the owner to the master', () => {
    expect(open({ master: true }).finish()).toContain('A ação bônus de Nádia foi gasta no Canhão.');
  });

  it.each([false, true])('says an attack after a walk cost nothing more (master %s)', (master) => {
    const t = open({ commanded: true, master });
    expect(t.text()).toContain('Sem novo custo · ');
    expect(t.finish()).toContain('O Canhão já tinha recebido a ordem: nada mais foi gasto.');
  });

  it('spends nothing more over a bonus action the owner had already used', () => {
    expect(open({ bonusUsed: true, master: true }).finish()).toContain(
      'O Canhão já tinha recebido a ordem: nada mais foi gasto.',
    );
  });

  it('says how many attacks the creature still has in this action', () => {
    expect(open({ attacks: 2 }).finish()).toContain(
      'Sua ação bônus foi gasta no Canhão. O Canhão ainda tem 1 ataque nesta ação.',
    );
    expect(open({ attacks: 2, commanded: true }).finish()).toContain(
      'nada mais foi gasto. O Canhão ainda tem 1 ataque nesta ação.',
    );
  });

  it('keeps what it said when it opened after the combat is read again', () => {
    const t = open();
    t.reread();
    expect(t.finish()).toContain('Sua ação bônus foi gasta no Canhão.');
  });

  it('says where the bonus action went on a sheet reopened for the damage', () => {
    const t = open({ commanded: true, resumed: true });
    expect(t.finish()).toContain('Sua ação bônus foi gasta no Canhão.');
  });
});
