import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  CombatantSide,
  EncounterMode,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { ActionGroups } from '../action-groups/action-groups';
import { AttackResult } from '../attack-sheet/attack-result';
import { MasterSpend } from './master-spend';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const orc = combatant({ id: 'o', label: 'Orc', movementLeftFt: 30, movementLeftDft: 300 });
const lira = combatant({
  id: 'l',
  label: 'Lira',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
});
const theatre = (revision: number) =>
  encounter({
    mode: EncounterMode.THEATRE,
    currentCombatantId: 'o',
    combatants: [orc, lira],
    revision,
  });

describe('the sentences of a combat without a map', () => {
  it('says, under "Movimento", whom the movement left, as a status', async () => {
    const state = new CombatState();
    state.apply(theatre(1));
    TestBed.configureTestingModule({
      providers: [
        {
          provide: CombatClient,
          useValue: fakeCombatClient({
            spendMovement: async () => ({
              encounter: theatre(2),
              movementLeftDft: 250,
              leftIds: ['l'],
            }),
          }),
        },
      ],
    });
    const fixture = TestBed.createComponent(MasterSpend);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('encounterId', 'enc');
    fixture.componentRef.setInput('subject', orc);
    fixture.componentRef.setInput('state', state);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    Array.from(el.querySelectorAll('button'))
      .find((b) => plain(b.textContent) === 'Gastar movimento')!
      .click();
    await settle(fixture);
    const said = el.querySelector('[role="status"] app-beside-note')!;
    expect(plain(said.textContent)).toContain('Orc saiu de perto de Lira.');
  });

  it('says the pair in the result of the attack, inside its live region', () => {
    const fixture = TestBed.createComponent(AttackResult);
    fixture.componentRef.setInput('targetLabel', 'Lira');
    fixture.componentRef.setInput('roll', { d20: { total: 19 }, sources: [] });
    fixture.componentRef.setInput('beside', 'Orc e Lira agora estão juntos.');
    fixture.detectChanges();
    const said = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="status"] app-beside-note',
    );
    expect(plain(said?.textContent)).toContain('Orc e Lira agora estão juntos.');
  });

  it("says a player's own movement under their \"Movimento\"", () => {
    const fixture = TestBed.createComponent(ActionGroups);
    const set = (k: string, v: unknown) => fixture.componentRef.setInput(k, v);
    set('options', create(TurnOptionsSchema, {}));
    set('own', lira);
    set('theatre', true);
    set('leftNote', 'Lira saiu de perto de Orc.');
    fixture.detectChanges();
    const said = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="status"] app-beside-note',
    );
    expect(plain(said?.textContent)).toContain('Lira saiu de perto de Orc.');
  });
});
