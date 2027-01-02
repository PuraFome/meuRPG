import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
  TargetInReachSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant } from './combat-testing';
import { mapAim, toldSide } from './target-side';

const PARTY = CombatantSide.PARTY;
const hero = (id: string, label: string) =>
  combatant({ id, label, kind: CombatantKind.PLAYER, side: PARTY });
const ALL = [
  hero('p', 'Pensantus'),
  hero('b', 'Brisa'),
  combatant({ id: 'g1', label: 'Goblin 1' }),
  combatant({ id: 'a', label: 'Aranha' }),
];
const rows = (...ids: string[]) => ids.map((id) => ({ id }));

describe('the side of who attacks', () => {
  it('puts the other side first, and says whose the rest is', () => {
    expect(toldSide(rows('p', 'g1', 'b'), ALL, 'p', false, true)).toEqual({
      rows: [
        { id: 'g1' },
        { id: 'p', ofSide: 'do seu lado', head: 'Do seu lado' },
        { id: 'b', ofSide: 'do seu lado' },
      ],
      foe: true,
    });
  });

  it("is the attacker's, with the article of a creature's name only", () => {
    const told = (who: string) => toldSide(rows('b', 'a'), ALL, who, true, true).rows;
    expect([told('g1'), told('a'), told('b')].map((r) => r.find((x) => x.head)?.head)).toEqual([
      'Do lado do Goblin 1',
      'Do lado da Aranha',
      'Do lado de Brisa',
    ]);
    expect(told('g1').map((r) => [r.id, !!r.ofSide])).toEqual([
      ['b', false],
      ['a', true],
    ]);
  });

  it('is nothing for what helps, which the order of the list says', () => {
    expect(toldSide(rows('p', 'g1'), ALL, 'p', false)).toEqual({
      rows: rows('p', 'g1'),
      foe: false,
    });
  });

  it('reads the same in two worlds that differ in a creature not offered, of either side', () => {
    const other = [
      ...ALL,
      combatant({ id: 'z', label: 'Zumbi', hidden: true }),
      hero('t', 'Toren'),
    ];
    const told = (all: typeof ALL) => toldSide(rows('g1', 'b'), all, 'p', false);
    expect(told(other)).toEqual(told(ALL));
    const marks = (all: typeof ALL) =>
      mapAim(all, 'g1', [create(TargetInReachSchema, { combatantId: 'b' })], 'b', true);
    expect(marks(other)).toEqual(marks(ALL));
  });
});

describe("the marks of the master's map", () => {
  const list = [
    create(TargetInReachSchema, { combatantId: 'b' }),
    create(TargetInReachSchema, { combatantId: 'p', tooFar: true }),
    create(TargetInReachSchema, { combatantId: 'a' }),
  ];

  it('rings the other side in reach and dims the rest while "Alvo" is open', () => {
    const aim = mapAim(ALL, 'g1', list, 'b', true)!;
    expect([[...aim.ring], [...aim.dim], aim.legend]).toEqual([
      ['b'],
      ['p'],
      'Alvo ao alcance do Goblin 1',
    ]);
  });

  it('rings the target in force alone once it is closed', () => {
    const aim = mapAim(ALL, 'g1', list, 'b', false)!;
    expect([[...aim.ring], [...aim.dim], aim.legend]).toEqual([['b'], [], 'Alvo do Goblin 1']);
    expect(mapAim(ALL, 'g1', list, '', false)).toBeNull();
  });
});
