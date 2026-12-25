import { create } from '@bufbuild/protobuf';
import { ChangeDetectionStrategy, Component } from '@angular/core';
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
import { BesideNote } from './beside-note';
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

/** The action groups as `CombatActions` uses them: the sentence is handed in. */
@Component({
  imports: [ActionGroups, BesideNote],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <app-action-groups [options]="options" [own]="own" [theatre]="true">
      <app-beside-note spend-note text="Lira saiu de perto de Orc." />
    </app-action-groups>
  `,
})
class Spender {
  readonly options = create(TurnOptionsSchema, {});
  readonly own = lira;
}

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

  const spend = async () => {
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
    const region = () => el.querySelector<HTMLElement>('.move > [role="status"]')!;
    const go = async () => {
      Array.from(el.querySelectorAll('button'))
        .find((b) => plain(b.textContent) === 'Gastar movimento')!
        .click();
      await settle(fixture);
    };
    return { fixture, el, state, region, go };
  };

  it('takes the sentence away when the mark is back, as after "Desfazer última ação"', async () => {
    const s = await spend();
    await s.go();
    expect(plain(s.region().textContent)).toContain('Orc saiu de perto de Lira.');
    s.state.apply(
      encounter({
        mode: EncounterMode.THEATRE,
        currentCombatantId: 'o',
        combatants: [{ ...orc, besideIds: ['l'] }, lira],
        revision: 3,
      }),
    );
    s.fixture.detectChanges();
    expect(plain(s.region().textContent)).toBe('');
    // Unmarked again afterwards, the old movement is not said again.
    s.state.apply(theatre(4));
    s.fixture.detectChanges();
    expect(plain(s.region().textContent)).toBe('');
  });

  it('takes no room while there is no sentence', async () => {
    const s = await spend();
    expect(s.region().classList).toContain('mr-live');
    expect(s.region().matches(':empty')).toBe(true);
  });

  it('says the pair in the result of the attack, inside its live region', () => {
    const fixture = TestBed.createComponent(AttackResult);
    fixture.componentRef.setInput('targetLabel', 'Lira');
    fixture.componentRef.setInput('roll', {
      d20: { total: 19, faces: [15], modifier: 4, diceCount: 1, diceSides: 20, countedIndex: 0 },
      sources: [],
    });
    fixture.componentRef.setInput('beside', 'Orc e Lira agora estão juntos.');
    fixture.detectChanges();
    const said = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="status"] app-beside-note',
    );
    expect(plain(said?.textContent)).toContain('Orc e Lira agora estão juntos.');
  });

  it('says a player\'s own movement under their "Movimento"', () => {
    const fixture = TestBed.createComponent(Spender);
    fixture.detectChanges();
    const said = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="status"] app-beside-note',
    );
    expect(plain(said?.textContent)).toContain('Lira saiu de perto de Orc.');
  });
});
