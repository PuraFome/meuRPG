import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
  CombatantState,
  GetTurnOptionsResponseSchema,
  ReadiedActionSchema,
  ReadiedKind,
  TargetInReachSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import {
  ContestAttackOptionSchema,
  ContestTargetSchema,
} from '../../../gen/meurpg/play/v1/contest_types_pb';
import { targetRows } from './attack-flow';
import { combatant, encounter } from './combat-testing';
import { attackRow, helpAllies, helpTargets } from './help-view';
import { readiedAim } from './readied-aim';
import { attackPickRows, castPickRows } from './target-pick';
import { targetRowsOf } from '../../pages/live-session/combat/contest-sheet/contest-sheet-view';

const plain = (s: string) => s.replace(/\u00a0/g, ' ');
const { PARTY, ENEMY } = CombatantSide;
const person = (id: string, label: string, state: CombatantState, side = PARTY) =>
  combatant({ id, label, state, side, kind: CombatantKind.PLAYER });
const brisa = person('b', 'Brisa', CombatantState.DOWN);
const toren = person('t', 'Toren', CombatantState.STABLE);
const tavo = person('v', 'Tavo', CombatantState.UNHURT);
const hob = combatant({ id: 'h', label: 'Hobgoblin', side: ENEMY });

/** The server's list, as a viewer got it: Brisa is down, the Hobgoblin stands. */
const listed = [
  create(TargetInReachSchema, { combatantId: 'h', label: 'Hobgoblin' }),
  create(TargetInReachSchema, { combatantId: 'b', label: 'Brisa', state: CombatantState.DOWN }),
];
const contest = create(ContestAttackOptionSchema, {
  targets: [
    create(ContestTargetSchema, { combatantId: 'h', eligible: true }),
    create(ContestTargetSchema, { combatantId: 'b', eligible: true }),
  ],
});
const bow = { rangeFt: 80, longRangeFt: 320 };

describe('a target at 0 hit points is said in every place it is picked', () => {
  const places: readonly (readonly [string, () => string[], string[]])[] = [
    [
      'the attack list, with the gender of the name',
      () => targetRows(listed, 80).map((r) => r.sub),
      ['', 'Caída'],
    ],
    [
      'an attack chosen on the map',
      () => attackPickRows(listed, bow).map((r) => r.label),
      ['Hobgoblin', 'Brisa (Caída)'],
    ],
    [
      'a spell chosen on the map',
      () => castPickRows(listed, 'me', false).map((r) => r.label),
      ['Hobgoblin', 'Brisa (Caída)'],
    ],
    [
      "the player's grapple and shove",
      () => targetRowsOf(contest, [hob, brisa]).map((r) => r.sub.split(' ')[0]),
      ['', 'Caída'],
    ],
  ];
  it.each(places)('%s', (_, read, want) => {
    expect(read().map(plain)).toEqual(want);
  });

  it('Help: the allies and the targets, and nothing of who stands', () => {
    const e = encounter({ combatants: [hob, brisa, toren, tavo] });
    expect(helpAllies(e, 'v')).toMatchObject([{ word: 'Caída' }, { word: 'Estável' }]);
    expect(helpAllies(e, 'b')).toMatchObject([{ word: 'Estável' }, { word: '' }]);
    const targets = helpTargets(create(GetTurnOptionsResponseSchema), e, 'h');
    const subs = targets.map((t) => plain(attackRow({ ...t, who: t.who }, t).sub));
    expect(subs.map((s) => s.split(' · ').slice(0, -1).join())).toEqual(['Caída', 'Estável', '']);
  });

  describe('a readied spell with no list from the server', () => {
    const aim = (actionKey: string) =>
      readiedAim(
        create(GetTurnOptionsResponseSchema, {
          options: { attacks: [{ attack: { key: 'spell:acid-splash', saveDc: 13 } }] },
        }),
        create(ReadiedActionSchema, { kind: ReadiedKind.SPELL, actionKey }),
        encounter({ combatants: [brisa, hob, tavo] }),
        'v',
      ).rows.map((r) => r.id);

    it('shows the other side first for one that harms', () => {
      expect(aim('spell:acid-splash')).toEqual(['h', 'b', 'v']);
    });

    it('shows the own side first for any other', () => {
      expect(aim('spell:light')).toEqual(['b', 'v', 'h']);
    });
  });
});
