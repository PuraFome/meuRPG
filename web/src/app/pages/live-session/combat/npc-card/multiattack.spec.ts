import { create } from '@bufbuild/protobuf';

import {
  type Attack,
  AttackSchema,
  CreatureActionSchema,
  CreatureMultiattackRoutineSchema,
  CreatureSchema,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { nextPartKey, routinesOf } from './multiattack';
import { attacksKnown, RoutineMemory } from './routine-attacks';

const part = (name: string, count = 1, kind = 'melee', countText = '') => ({
  name,
  count,
  kind,
  countText,
});

const action = (name: string, namePt: string, hasAttack: boolean, routines: object[][] = []) =>
  create(CreatureActionSchema, {
    name,
    namePt,
    hasAttack,
    multiattack: routines.map((attacks) =>
      create(CreatureMultiattackRoutineSchema, { attacks: attacks as never }),
    ),
  });

const attack = (key: string, namePt: string): Attack =>
  create(AttackSchema, { key, name: namePt, namePt });

describe('routinesOf: the Multiattack routines of a creature', () => {
  it('is empty with no stat block and for a creature with no Multiattack', () => {
    expect(routinesOf(null, [])).toEqual([]);
    const plain = create(CreatureSchema, { actions: [action('Slam', 'Pancada', true)] });
    expect(routinesOf(plain, [attack('basic:0', 'Pancada')])).toEqual([]);
  });

  it('the animated armor has one routine, two slams, written in Portuguese', () => {
    const armor = create(CreatureSchema, {
      actions: [
        action('Multiattack', 'Ataques múltiplos', false, [[part('Slam', 2)]]),
        action('Slam', 'Pancada', true),
      ],
    });
    const [only, ...rest] = routinesOf(armor, [attack('basic:0', 'Pancada')]);
    expect(rest).toEqual([]);
    expect(only.label).toBe('2 × Pancada');
    expect(only.total).toBe(2);
    expect(only.parts).toEqual([{ name: 'Pancada', count: 2, attackKey: 'basic:0' }]);
  });

  it('the brown bear: bite and claws are one routine of two attacks, each with its own attack', () => {
    const bear = create(CreatureSchema, {
      actions: [
        action('Multiattack', 'Ataques múltiplos', false, [
          [part('Bite', 1, 'ability'), part('Claws', 1)],
        ]),
        action('Bite', 'Mordida', true),
        action('Claws', 'Garras', true),
      ],
    });
    const [only] = routinesOf(bear, [attack('basic:0', 'Mordida'), attack('basic:1', 'Garras')]);
    expect(only.label).toBe('1 × Mordida + 1 × Garras');
    expect(only.total).toBe(2);
    expect(only.parts.map((p) => p.attackKey)).toEqual(['basic:0', 'basic:1']);
  });

  it('a choice between routines lists each one, and a part that is no attack (a spell, a gaze) does not count', () => {
    const naga = create(CreatureSchema, {
      actions: [
        action('Multiattack', 'Ataques múltiplos', false, [
          [part('Longsword', 2)],
          [part('Longbow', 1, 'ranged')],
          [part('Frightful Presence', 1, 'ability'), part('Longsword', 1)],
        ]),
        action('Longsword', 'Espada longa', true),
        action('Longbow', 'Arco longo', true),
        action('Frightful Presence', 'Presença Aterradora', false),
      ],
    });
    const routines = routinesOf(naga, [
      attack('basic:0', 'Espada longa'),
      attack('basic:1', 'Arco longo'),
    ]);
    expect(routines.map((r) => r.total)).toEqual([2, 1, 1]);
    expect(routines[2].label).toBe('1 × Presença Aterradora + 1 × Espada longa');
  });
});

describe('nextPartKey: the next attack of a routine', () => {
  const part = (attackKey: string, count = 1) => ({ name: attackKey, count, attackKey });
  const gargoyle = [part('bite'), part('claws')]; // the bears have the same shape
  const twoThenOne = [part('bite', 2), part('claws')];

  it('starts at the first part and goes on once its count is made', () => {
    expect(nextPartKey(gargoyle, [])).toBe('bite');
    expect(nextPartKey(gargoyle, ['bite'])).toBe('claws');
    expect(nextPartKey(gargoyle, ['claws'])).toBe('bite'); // the claws first, by hand
    expect(nextPartKey(twoThenOne, ['bite'])).toBe('bite');
    expect(nextPartKey(twoThenOne, ['bite', 'bite'])).toBe('claws');
  });

  it('has nothing to go on to when every part is made', () => {
    expect(nextPartKey(gargoyle, ['claws', 'bite'])).toBe('');
  });

  it('rules no part out for an attack out of the routine', () => {
    expect(nextPartKey(gargoyle, ['bow'])).toBe('bite');
  });

  it('skips a part the card has no attack for', () => {
    expect(nextPartKey([part(''), part('claws')], [])).toBe('claws');
  });
});

describe('attacksKnown: what the log and the card know of the turn', () => {
  const line = (id: string, key: string) => ({ id, key });
  const sent = (key: string, ...before: string[]) => ({ key, before: new Set(before) });
  const start = (made: number, ...ids: string[]) => ({ ids: new Set(ids), made });

  it('takes a roll the log does not have yet, before any older line of the round', () => {
    const log = [line('1', 'tail')];
    expect(attacksKnown(log, 0, [sent('bite', '1')])).toEqual(['bite']);
    expect(attacksKnown(log, 1, [sent('bite', '1')], start(0, '1'))).toEqual(['bite']);
  });

  it('leaves the log alone to speak once it has the roll', () => {
    const log = [line('1', 'claw')];
    expect(attacksKnown(log, 2, [sent('claw')], start(0))).toEqual(['claw']);
  });

  it('matches one line to one roll', () => {
    const log = [line('1', 'claw')];
    const rolls = [sent('claw'), sent('claw')];
    expect(attacksKnown(log, 2, rolls, start(0))).toEqual(['claw', 'claw']);
  });

  it('keeps the lines since the first roll when the log is ahead of the count', () => {
    const log = [line('2', 'claw'), line('1', 'bite')];
    expect(attacksKnown(log, 1, [], start(0))).toEqual(['claw', 'bite']);
  });

  it('keeps as many older lines as the count had at the first roll', () => {
    const log = [line('2', 'claw'), line('1', 'bite'), line('0', 'tail')];
    expect(attacksKnown(log, 2, [], start(1, '1', '0'))).toEqual(['claw', 'bite']);
  });

  it('reads the newest lines the count leaves room for with no roll of the card', () => {
    const log = [line('2', 'claw'), line('1', 'tail')];
    expect(attacksKnown(log, 1)).toEqual(['claw']);
    expect(attacksKnown(log, 0)).toEqual([]);
  });
});

/** What happens between two rolls: the card reads the log, the options (the server's count), both or neither. */
const BETWEEN = [[], ['log'], ['options'], ['log', 'options']] as const;
type Read = (typeof BETWEEN)[number];

/** Every way of reading before, between and after `rolls` rolls. */
function everyOrder(rolls: number): Read[][] {
  let orders: Read[][] = [[]];
  for (let gap = 0; gap <= rolls; gap++) {
    orders = orders.flatMap((order) => BETWEEN.map((read) => [...order, read]));
  }
  return orders;
}

/** One turn: each roll is a line the server adds; the card sees only what it last read. The log is read at the end. */
function play(keys: readonly string[], order: readonly Read[], older: readonly string[]) {
  const memory = new RoutineMemory();
  let server = older.map((key, i) => ({ id: `old-${i}`, key }));
  let count = 0;
  let lines: typeof server = [];
  let made = 0;
  let logRead = false;
  const read = (reads: Read) => {
    for (const what of reads) {
      if (what === 'log') {
        lines = server;
        logRead = true;
      } else {
        made = count;
      }
    }
  };
  keys.forEach((key, i) => {
    read(order[i]);
    const seen = { lines, made, logRead: logRead && lines.length > 0 };
    server = [{ id: `line-${i}`, key }, ...server];
    count++;
    memory.rolled('npc', key, seen);
  });
  read(order[keys.length]);
  read(['log']);
  return memory.known('npc', lines, made);
}

describe('RoutineMemory: every order of roll, log read and options read', () => {
  const routine = (...parts: [string, number][]) =>
    parts.map(([key, count]) => ({ name: key, count, attackKey: key }));
  const xorn = routine(['claw', 3], ['bite', 1]);
  const marilith = routine(['longsword', 6], ['tail', 1]);
  const times = (key: string, n: number) => Array<string>(n).fill(key);

  it.each([
    ['the xorn after one claw', xorn, times('claw', 1), [], 'claw'],
    ['the xorn after two claws', xorn, times('claw', 2), [], 'claw'],
    ['the xorn after three claws', xorn, times('claw', 3), [], 'bite'],
    ['the xorn, a claw of earlier in the round', xorn, times('claw', 2), ['claw'], 'claw'],
    ['the xorn, a tail of earlier in the round', xorn, times('claw', 2), ['tail'], 'claw'],
    ['the marilith after four longswords', marilith, times('longsword', 4), [], 'longsword'],
  ])('%s: each roll is known once', (_name, parts, keys, older, next) => {
    const wrong = everyOrder(keys.length).filter((order) => {
      const known = play(keys, order, older);
      // With the log and the count read at the end, no line of earlier in the round is left.
      return (
        [...known].sort().join() !== [...keys].sort().join() || nextPartKey(parts, known) !== next
      );
    });
    expect(wrong.slice(0, 3)).toEqual([]);
  });

  it('matches two rolls of the same attack to their two lines, the log read between them', () => {
    const log = [
      { id: '2', key: 'claw' },
      { id: '1', key: 'claw' },
    ];
    const rolls = [
      { key: 'claw', before: new Set<string>() },
      { key: 'claw', before: new Set(['1']) },
    ];
    expect(attacksKnown(log, 2, rolls, { ids: new Set(), made: 0 })).toEqual(['claw', 'claw']);
  });
});

describe('RoutineMemory: how long a pick by hand stands', () => {
  const line = (id: string, key: string) => ({ id, key });
  const claw = { lines: [], made: 0, logRead: true };

  it('is not spent by the line of an earlier roll of the same attack, read before the pick or after it', () => {
    for (const read of [[line('1', 'claw')], []]) {
      const memory = new RoutineMemory();
      memory.rolled('xorn', 'claw', claw);
      memory.pick('xorn', 'claw', read);
      expect(memory.hand('xorn', [line('1', 'claw')], 1)).toBe('claw');
      expect(memory.hand('xorn', [line('2', 'claw'), line('1', 'claw')], 2)).toBe('');
    }
  });

  it('made with the log not read, is over at a line of this turn only', () => {
    const memory = new RoutineMemory();
    memory.pick('xorn', 'claw', null);
    expect(memory.hand('xorn', null, 0)).toBe('claw');
    expect(memory.hand('xorn', [line('1', 'claw')], 0)).toBe('claw');
    expect(memory.hand('xorn', [line('1', 'claw')], 1)).toBe('');
  });

  it('is spent by the roll of its creature', () => {
    const memory = new RoutineMemory();
    memory.pick('xorn', 'claw', []);
    memory.rolled('xorn', 'claw', claw);
    expect(memory.hand('xorn', [], 0)).toBe('');
  });
});
