import type { CreatureSummary } from '../../../gen/meurpg/rules/v1/rules_pb';
import { type MonsterKind, kindSub, monsterGroups, savedKinds, withPicked } from './monster-kinds';

const kind = (over: Partial<MonsterKind> = {}): MonsterKind => ({
  key: 'monster:goblin',
  namePt: 'Goblin',
  name: '',
  count: 6,
  hidden: true,
  kept: 6,
  ...over,
});

describe('savedKinds', () => {
  it('opens with the kept numbers and how the point starts them', () => {
    expect(
      savedKinds({
        pointId: 'p',
        pointName: 'P',
        hp: 'average',
        hidden: false,
        groups: [{ key: 'a', namePt: 'A', count: 2 }],
      }),
    ).toEqual([{ key: 'a', namePt: 'A', name: '', count: 2, hidden: false, kept: 2 }]);
    expect(savedKinds(null)).toEqual([]);
  });
});

describe('withPicked', () => {
  const bandit = { key: 'monster:bandit', namePt: 'Bandido' } as CreatureSummary;

  it('lists a new creature with one, hidden, and counts it up to the most', () => {
    let list = withPicked([], bandit, 10);
    expect(list).toEqual([
      { key: 'monster:bandit', namePt: 'Bandido', name: '', count: 1, hidden: true, kept: null },
    ]);
    for (let i = 0; i < 13; i++) {
      list = withPicked(list, bandit, 10);
    }
    expect(list[0].count).toBe(10);
  });

  it('never lowers a number already past the most', () => {
    expect(
      withPicked([kind({ count: 12 })], { key: 'monster:goblin' } as CreatureSummary, 10),
    ).toEqual([kind({ count: 12 })]);
  });
});

describe('kindSub', () => {
  it('names the copies, and the kept number only when it changed', () => {
    expect(kindSub(kind())).toBe('Vira Goblin 1 a 6');
    expect(kindSub(kind({ count: 2 }))).toBe('Vira Goblin 1 e 2 · No encontro: 6');
    expect(kindSub(kind({ count: 0 }))).toBe('No encontro: 6');
    expect(kindSub(kind({ count: 1, name: 'Capanga', kept: null }))).toBe('Vira Capanga');
    expect(kindSub(kind({ count: 0, kept: null }))).toBe('');
  });
});

describe('monsterGroups', () => {
  it('sends each kind with its own hidden, and none at 0', () => {
    expect(
      monsterGroups([
        kind({ key: 'a', count: 2, name: 'Capanga', hidden: false }),
        kind({ key: 'b', count: 0 }),
        kind({ key: 'c', count: 1 }),
      ]),
    ).toEqual([
      { creatureKey: 'a', count: 2, name: 'Capanga', hidden: false },
      { creatureKey: 'c', count: 1, name: '', hidden: true },
    ]);
  });
});
