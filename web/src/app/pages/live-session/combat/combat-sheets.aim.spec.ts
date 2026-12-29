import { TestBed } from '@angular/core/testing';

import { DiceMode, DicePreference } from '../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import type {
  GetTurnOptionsResponse,
  TargetInReach,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { CombatState } from '../../../core/combat/combat-state';
import type { AttackSheetData } from './attack-sheet/attack-sheet-types';
import { CombatSheets } from './combat-sheets';
import type { CombatSheetsContext } from './combat-sheets-context';

// The player taps the target on the map: the sheet opens with the list as it is then, not as it was when "Atacar" was pressed.

const optionsWith = (...ids: string[]) =>
  ({
    options: {
      attacks: [{ attack: { key: 'attack:bow', namePt: 'Arco', rangeFt: 80 } }],
      spells: [],
    },
    attackTargets: [
      {
        attackKey: 'attack:bow',
        targets: ids.map((id) => ({ combatantId: id, label: id }) as unknown as TargetInReach),
        distances: [],
      },
    ],
    maneuverDice: [],
  }) as unknown as GetTurnOptionsResponse;

describe('CombatSheets: a target picked on the map', () => {
  it('opens the sheet with the list read while the person picked', () => {
    const toren = combatant({ id: 't', label: 'Toren' });
    const state = new CombatState();
    state.apply(encounter({ currentCombatantId: 't', combatants: [toren] }));
    let options = optionsWith('g', 'h');
    let picked: ((target: string | null) => void) | undefined;
    const open = vi.fn(() => ({ afterClosed: () => ({ subscribe: () => undefined }) }));
    const ctx = {
      dialog: { open },
      campaignId: () => 'c',
      encounter: () => state.encounter(),
      own: () => toren,
      options: () => options,
      creatureOptions: () => new Map(),
      optionsSettling: () => false,
      subject: () => toren,
      isMaster: () => false,
      diceMode: () => DiceMode.APP,
      preference: () => DicePreference.APP,
      state: () => state,
      target: () => ({
        attack: (
          _build: () => AttackSheetData,
          _reading: () => boolean,
          then: (target: string | null) => void,
        ) => {
          picked = then;
          return true;
        },
      }),
    } as unknown as CombatSheetsContext;

    TestBed.runInInjectionContext(() => new CombatSheets(ctx)).attack({ key: 'attack:bow' });
    options = optionsWith('h');
    picked!('g');

    const data = (open.mock.calls[0] as unknown as [unknown, { data: AttackSheetData }])[1].data;
    expect(data.target).toBe('g');
    expect(data.targets.map((t) => t.combatantId)).toEqual(['h']);
  });
});
