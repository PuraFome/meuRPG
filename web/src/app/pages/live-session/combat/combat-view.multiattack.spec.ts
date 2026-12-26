// The master's card after a reload (RN-29): the combat log says which attack of the routine the creature on turn made.
import { create } from '@bufbuild/protobuf';

import {
  CombatLogEntrySchema,
  CombatLogKind,
  EncounterMode,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { CreatureActionSchema, CreatureSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

const action = (name: string, namePt: string, multiattack: object[] = []) =>
  create(CreatureActionSchema, { name, namePt, hasAttack: !multiattack.length, multiattack });

const gargoyle = create(CreatureSchema, {
  actions: [
    action('Multiattack', 'Ataques múltiplos', [
      {
        attacks: [
          { name: 'Bite', count: 1 },
          { name: 'Claws', count: 1 },
        ],
      },
    ]),
    action('Bite', 'Mordida'),
    action('Claws', 'Garras'),
  ],
});

const attack = (key: string, namePt: string) => ({
  key,
  namePt,
  attackBonus: 4,
  saveDc: 0,
  damage: '1d6',
  damageTypePt: 'perfurante',
  rangeFt: 5,
  longRangeFt: 0,
});

describe("CombatView: the next attack of a creature's Multiattack", () => {
  it('after a reload the card goes on from what the log says was made', async () => {
    const npc = combatant({
      id: 'g',
      label: 'Gárgula',
      bestiaryCreatureKey: 'monster:gargoyle',
      actionUsed: true,
      placed: false,
    });
    const { fixture, el } = mountCombatView({
      master: true,
      enc: encounter({
        mode: EncounterMode.THEATRE,
        mapId: '',
        currentCombatantId: 'g',
        combatants: [npc],
      }),
      creatures: { statBlock: async () => gargoyle },
      turnOptions: () =>
        ({
          options: {
            attacks: [
              { attack: attack('basic:0', 'Mordida'), enabled: true },
              { attack: attack('basic:1', 'Garras'), enabled: true },
            ],
            spells: [],
            economy: { attacksPerAction: 2, attacksLeft: 1 },
          },
          attackTargets: [],
        }) as never,
      api: {
        log: () => ({
          rounds: [
            {
              round: 2,
              entries: [
                create(CombatLogEntrySchema, {
                  id: 'e1',
                  kind: CombatLogKind.ATTACK,
                  round: 2,
                  actorId: 'g',
                  key: 'basic:0',
                }),
              ],
            },
          ],
          undoableEventId: 'e1',
        }),
      },
    });
    await settle(fixture);
    await settle(fixture);
    const checked = el.querySelector<HTMLInputElement>('input[name="npc-attack"]:checked');
    expect(checked?.value).toBe('basic:1');
  });
});
