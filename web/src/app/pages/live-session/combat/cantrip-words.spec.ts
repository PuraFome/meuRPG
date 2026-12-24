import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { CharacterSchema } from '../../../../gen/meurpg/characters/v1/characters_pb';
import { DiceMode, DicePreference } from '../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { CombatantSchema, EncounterMode } from '../../../../gen/meurpg/play/v1/combat_pb';
import {
  AttackKind,
  AttackOptionSchema,
  AttackSchema,
  DerivedSheetSchema,
  TurnOptionsSchema,
} from '../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../core/combat/combat-client-testing';
import { CombatState } from '../../../core/combat/combat-state';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { readySpellRows } from '../../../core/combat/ready';
import { attackNumbers } from '../../../core/combat/target-pick';
import { changeRows } from '../../../core/levelup/levelup-summary';
import { toCharacterSheetVm } from '../../character-sheet/character-sheet-map';
import { CombatColumn } from '../../character-sheet/combat-column/combat-column';
import type { FullSheetVm } from '../../character-sheet/character-sheet.types';
import { ActionGroups } from './action-groups/action-groups';
import { AttackSheet, type AttackSheetData } from './attack-sheet/attack-sheet';
import { AttackChoice } from './npc-card/attack-choice';

/**
 * What a cantrip made with a weapon adds (#868), on every place that draws its line: the server's words, marked "Truque" as a spell
 * cantrip's row is. An empty text draws nothing.
 */
const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const ON_HIT = '+1d8 trovejante no acerto';
const OTHER = 'outra criatura a até 1,5 m: 1d8 + 3 de fogo';

type Init = MessageInitShape<typeof AttackSchema>;
const line = (more: Init = {}) =>
  create(AttackSchema, {
    key: 'spell:lamina@mesa@attack:dagger',
    namePt: 'Lâmina de Brasa com Adaga',
    kind: AttackKind.WEAPON,
    castSpellKey: 'spell:lamina@mesa',
    castAddsPt: ON_HIT,
    attackBonus: 6,
    rangeFt: 5,
    damage: '1d4+3',
    damageTypePt: 'perfurante',
    ...(more as object),
  });
/** A spell's own cantrip: marked, and it adds nothing to a weapon. */
const beam = line({
  key: 'spell:rajada',
  namePt: 'Rajada Mística',
  kind: AttackKind.SPELL,
  castSpellKey: '',
  castAddsPt: '',
});
const dagger = line({ key: 'equipment:dagger', namePt: 'Adaga', castSpellKey: '', castAddsPt: '' });

const option = (attack: ReturnType<typeof line>) =>
  create(AttackOptionSchema, { enabled: true, attack });
const options = (attack: ReturnType<typeof line>) =>
  create(TurnOptionsSchema, { attacks: [option(attack)] });

function rowOf(attack: ReturnType<typeof line>): string {
  const fixture = TestBed.createComponent(ActionGroups);
  fixture.componentRef.setInput('options', options(attack));
  fixture.componentRef.setInput(
    'own',
    create(CombatantSchema, { id: 'me', label: 'Brisa', mine: true }),
  );
  fixture.detectChanges();
  return plain((fixture.nativeElement as HTMLElement).querySelector('app-action-row')!.textContent);
}

function sheetOf(attack: ReturnType<typeof line>): string {
  const state = new CombatState();
  state.apply(
    encounter({
      mode: EncounterMode.GRID,
      currentCombatantId: 't',
      combatants: [
        combatant({ id: 't', label: 'Brisa', mine: true }),
        combatant({ id: 'g1', label: 'Goblin 1' }),
      ],
    }),
  );
  const data: AttackSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 't',
    round: 1,
    attack,
    diceMode: DiceMode.APP,
    preference: DicePreference.APP,
    state,
    targets: [],
  };
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({}) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  fixture.detectChanges();
  return plain((fixture.nativeElement as HTMLElement).querySelector('.sheet__titles')!.textContent);
}

function characterOf(attack: ReturnType<typeof line>): string {
  const vm = toCharacterSheetVm(
    create(CharacterSchema, {
      sheet: { content: { case: 'full', value: {} } },
      derived: create(DerivedSheetSchema, { attacks: [attack] }),
    }),
  );
  const fixture = TestBed.createComponent(CombatColumn);
  // The sheet's other blocks are empty: only the attack table is read.
  fixture.componentRef.setInput('sheet', {
    kind: 'full',
    attacks: (vm.sheet as FullSheetVm).attacks,
    gear: [],
    itemModifiers: [],
    shieldIdle: false,
    spellcasting: [],
    spells: [],
    spellSlots: [],
    pactSlots: null,
    grantedSpells: [],
    speedExtras: [],
    breathWeapon: '',
  });
  fixture.detectChanges();
  return plain((fixture.nativeElement as HTMLElement).querySelector('tbody tr')!.textContent);
}

function masterOf(attack: ReturnType<typeof line>): string {
  const fixture = TestBed.createComponent(AttackChoice);
  fixture.componentRef.setInput('attacks', [attack]);
  fixture.detectChanges();
  return plain((fixture.nativeElement as HTMLElement).querySelector('label')!.textContent);
}

const readyOf = (attack: ReturnType<typeof line>) => plain(readySpellRows(options(attack))[0]?.sub);

function levelUpOf(attack: ReturnType<typeof line>): string {
  const sheet = (attackBonus: number) =>
    create(DerivedSheetSchema, { attacks: [{ ...attack, attackBonus }] });
  const rows = changeRows(sheet(5), sheet(6), {
    classKey: 'class:wizard',
    hpSub: '',
    cantrips: [],
    spells: [],
    prepared: [],
    spellbook: false,
    spellsMissing: 0,
  });
  const row = rows.find((r) => r.key.startsWith('attack-'));
  return plain(`${row?.after ?? ''} ${row?.sub ?? ''}`);
}

const PLACES: readonly {
  place: string;
  draw: (a: ReturnType<typeof line>) => string;
  says: (adds: string) => string[];
}[] = [
  { place: 'the row in "Ataques"', draw: rowOf, says: (a) => ['Truque · +6 para acertar', a] },
  { place: "the attack's sheet", draw: sheetOf, says: (a) => [`Truque · ${a}`] },
  { place: "the character's sheet", draw: characterOf, says: (a) => [`Truque · ${a}`] },
  { place: "the master's list of attacks", draw: masterOf, says: (a) => ['Truque · 1d4 + 3', a] },
  { place: '"Preparar"', draw: readyOf, says: (a) => ['Truque · 1d4 + 3', a] },
  {
    place: 'the bar of the target on the map',
    draw: (a) => plain(attackNumbers(a)),
    says: (a) => [`1d4 + 3 perfurante · Truque · ${a}`],
  },
  { place: 'the summary of a new level', draw: levelUpOf, says: (a) => [`Truque · ${a}`] },
];

describe('what a weapon cantrip adds, on every place that draws its line (#868)', () => {
  for (const { place, draw, says } of PLACES) {
    it(`${place} says it in the server's words, marked "Truque"`, () => {
      for (const adds of [ON_HIT, OTHER]) {
        TestBed.resetTestingModule();
        const text = draw(line({ castAddsPt: adds }));
        for (const words of says(adds)) {
          expect(text).toContain(words);
        }
      }
    });

    it(`${place} is marked "Truque" while the spell adds nothing, with no separator left over`, () => {
      const text = draw(line({ castAddsPt: '' }));
      expect(text.match(/Truque/g)).toHaveLength(1);
      expect(text).not.toMatch(/·\s*$|· ·/);
    });

    it(`${place} draws nothing of it for a weapon with no cantrip`, () => {
      const text = draw(dagger);
      expect(text).not.toContain('Truque');
      expect(text).not.toContain('no acerto');
      expect(text).not.toMatch(/·\s*$|· ·/);
    });
  }

  for (const { place, draw } of PLACES) {
    it(`${place} says once both what the cantrip adds and the damage of another type the attack has`, () => {
      const text = draw(line({ bonusParts: [{ amount: 3, damageTypePt: 'frio' }] }));
      expect(text.split(ON_HIT)).toHaveLength(2);
      expect(text.match(/\+ 3 (de )?frio/g)).toHaveLength(1);
      expect(text).not.toMatch(/·\s*$|· ·/);
    });
  }

  it('leaves a spell cantrip marked as before, with no words of a weapon', () => {
    expect(rowOf(beam)).toContain('Truque · +6 para acertar');
    expect(sheetOf(beam)).not.toContain('Truque');
    TestBed.resetTestingModule();
    expect(masterOf(beam)).toContain('Truque · 1d4 + 3');
    expect(characterOf(beam)).not.toContain('Truque');
  });
});
