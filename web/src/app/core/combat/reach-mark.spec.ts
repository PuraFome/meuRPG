import { create } from '@bufbuild/protobuf';

import {
  AttackDistance,
  AttackDistanceOptionSchema,
  TargetInReachSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../gen/meurpg/play/v1/combat_rolls_pb';
import {
  distanceAttackOf,
  distanceRow,
  reachChoices,
  reachLabel,
  withDistance,
  withMark,
} from './reach-mark';
import { AttackSchema, DamageFigureKind } from '../../../gen/meurpg/rules/v1/rules_pb';

describe('the mark "beyond reach" of a cast without a map (#1475)', () => {
  it('defaults to "ao alcance" and offers "além do alcance", or "a mais de 1,5 m" for Touch', () => {
    expect(reachChoices('ranged')).toEqual([
      { value: false, label: 'Ao alcance' },
      { value: true, label: 'Além do alcance' },
    ]);
    expect(reachChoices('touch')[1]).toEqual({ value: true, label: 'A mais de 1,5 m' });
  });

  it('says 9 m for a Touch spell made Distant, and keeps "além do alcance" for a ranged one', () => {
    expect(reachChoices('touch', true)[1]).toEqual({ value: true, label: 'A mais de 9 m' });
    expect(reachChoices('ranged', true)[1]).toEqual({ value: true, label: 'Além do alcance' });
  });

  it('names the group of a target', () => {
    expect(reachLabel('Toren')).toBe('Distância de Toren');
  });

  it('adds and drops a mark without repeating it', () => {
    expect(withMark([], 'a', true)).toEqual(['a']);
    expect(withMark(['a'], 'a', true)).toEqual(['a']);
    expect(withMark(['a', 'b'], 'a', false)).toEqual(['b']);
  });
});

const { BESIDE, IN_REACH, LONG, BEYOND } = AttackDistance;
const words = (t: string) => t.replace(/\u00a0/g, ' ');
const option = (distance: AttackDistance, fromFt: number, toFt: number) =>
  create(AttackDistanceOptionSchema, { distance, fromFt, toFt });
const bow = [
  option(BESIDE, 0, 5),
  option(IN_REACH, 0, 150),
  option(LONG, 150, 600),
  option(BEYOND, 600, 0),
];
const spear = [
  option(BESIDE, 0, 5),
  option(IN_REACH, 0, 30),
  option(LONG, 30, 120),
  option(BEYOND, 120, 0),
];
const claw = [option(BESIDE, 0, 5), option(IN_REACH, 0, 10), option(BEYOND, 10, 0)];
const seen = (distances: readonly AttackDistance[], beside = false) =>
  create(TargetInReachSchema, {
    combatantId: 'x',
    beside,
    atDistance: distances.map((distance) => ({ distance, rollMode: RollMode.NORMAL })),
  });
const RANGED = { ranged: true, thrownMelee: false };
const THROWN = { ranged: false, thrownMelee: true };
const REACH = { ranged: false, thrownMelee: false };
const row = (over: Partial<Parameters<typeof distanceRow>[0]> = {}) =>
  distanceRow({
    distances: bow,
    target: seen([BESIDE, IN_REACH, LONG, BEYOND]),
    attack: RANGED,
    master: true,
    picked: null,
    ...over,
  })!;

describe('how far the target is, in a combat without a map (nm-05)', () => {
  it('has no row on a map, without options or without entries', () => {
    expect(
      distanceRow({
        distances: [],
        target: seen([IN_REACH]),
        attack: RANGED,
        master: true,
        picked: null,
      }),
    ).toBeNull();
    expect(
      distanceRow({ distances: bow, target: seen([]), attack: RANGED, master: true, picked: null }),
    ).toBeNull();
    expect(
      distanceRow({
        distances: bow,
        target: undefined,
        attack: RANGED,
        master: true,
        picked: null,
      }),
    ).toBeNull();
  });

  it('draws the entries of the target as chips, in the order of the options, and opens "Ao alcance"', () => {
    const r = row({ target: seen([BEYOND, IN_REACH, BESIDE, LONG]) });
    expect(r.chips.map((c) => words(c.label))).toEqual([
      'Junto (1,5 m)',
      'Ao alcance',
      'Longe',
      'Além do alcance',
    ]);
    expect(r.value).toBe(IN_REACH);
    expect(words(r.line)).toBe('Até 45 m.');
  });

  it('says the line of each choice of a ranged weapon, the master', () => {
    const line = (picked: AttackDistance) => words(row({ picked }).line);
    expect(line(BESIDE)).toBe('A até 1,5 m: atirar com um inimigo junto tem desvantagem.');
    expect(line(LONG)).toBe('De 45 m a 180 m: desvantagem.');
    expect(line(BEYOND)).toBe('Além do alcance. O app avisa antes de rolar.');
    const beyond = row({ picked: BEYOND });
    expect([beyond.mark, beyond.refused, beyond.beyondFt]).toEqual(['gavel', false, 600]);
  });

  it('refuses a player beyond the range, with the block mark', () => {
    const r = row({ master: false, picked: BEYOND, target: seen([IN_REACH, LONG, BEYOND]) });
    expect(words(r.line)).toBe('Mais de 180 m: o ataque não chega.');
    expect([r.mark, r.refused]).toEqual(['block', true]);
  });

  it('says the lines of a thrown weapon and opens it beside', () => {
    const thrown = (picked: AttackDistance | null) =>
      row({ distances: spear, attack: THROWN, picked });
    expect(thrown(null).value).toBe(BESIDE);
    expect(words(thrown(null).line)).toBe('A até 1,5 m: corpo a corpo, sem arremessar.');
    expect(words(thrown(IN_REACH).line)).toBe('Até 9 m, arremessada.');
    expect(words(thrown(LONG).line)).toBe('De 9 m a 36 m, arremessada: desvantagem.');
  });

  it('opens a thrown weapon beside only with a reach of 1,5 m', () => {
    const opens = (reachFt: number) =>
      row({
        distances: spear,
        attack: distanceAttackOf({ melee: true, longRangeFt: 120, reachFt }),
      }).value;
    expect([opens(0), opens(5), opens(10)]).toEqual([BESIDE, BESIDE, IN_REACH]);
  });

  it("takes an attack for thrown by its long range, as a creature's javelin has no mark of its own", () => {
    const of = (melee: boolean, longRangeFt: number, reachFt = 0) =>
      distanceAttackOf({ melee, longRangeFt, reachFt }).thrownMelee;
    expect([of(true, 120), of(true, 0), of(false, 600), of(true, 10, 10)]).toEqual([
      true,
      false,
      false,
      false,
    ]);
  });

  it('says the lines of a reach of 3 m, with no "Longe"', () => {
    const r = (picked: AttackDistance) =>
      row({ distances: claw, attack: REACH, target: seen([BESIDE, IN_REACH, BEYOND]), picked });
    expect(words(r(BESIDE).line)).toBe('A até 1,5 m.');
    expect(words(r(IN_REACH).line)).toBe('Até 3 m.');
  });

  it('tells a player whose target is beside them, with no chips, and sends beside', () => {
    const r = row({ master: false, target: seen([BESIDE], true), distances: bow.slice(1) });
    expect([r.together, r.chips.length, r.value]).toEqual([true, 0, BESIDE]);
  });

  it('opens the master beside a target that is beside, with its chips', () => {
    const r = row({ target: seen([BESIDE, IN_REACH], true) });
    expect([r.together, r.value, r.chips.length]).toEqual([false, BESIDE, 2]);
  });

  it('takes the mode, the sources and the critical from the entry chosen', () => {
    const t = create(TargetInReachSchema, {
      combatantId: 'x',
      rollMode: RollMode.NORMAL,
      atDistance: [{ distance: LONG, rollMode: RollMode.DISADVANTAGE, criticalOnHit: true }],
    });
    expect(withDistance(t, LONG)).toMatchObject({
      rollMode: RollMode.DISADVANTAGE,
      criticalOnHit: true,
    });
    expect(withDistance(t, null)).toBe(t);
  });

  const javelin = create(AttackSchema, {
    damage: '2d6+2',
    appFigure: { kind: DamageFigureKind.THROWN, damage: '1d6+2' },
  });
  const marked = create(TargetInReachSchema, {
    combatantId: 'x',
    atDistance: [BESIDE, IN_REACH, LONG, BEYOND].map((distance) => ({
      distance,
      thrownFigure: distance !== BESIDE,
    })),
  });

  it('says the dice of an attack with a thrown figure, beside and in reach', () => {
    const line = (picked: AttackDistance) =>
      row({ distances: spear, attack: THROWN, target: marked, figured: javelin, picked });
    expect(words(line(BESIDE).line)).toBe('A até 1,5 m: corpo a corpo, sem arremessar. 2d6 + 2.');
    expect(words(line(IN_REACH).line)).toBe('Até 9 m, arremessada: 1d6 + 2 no lugar de 2d6 + 2.');
    expect(words(line(LONG).line)).toBe('De 9 m a 36 m, arremessada: desvantagem.');
    const says = [BESIDE, IN_REACH, LONG, BEYOND].map((d) => line(d).saysThrow);
    expect(says).toEqual([false, true, false, false]);
  });

  it('takes the thrown figure of the entry chosen', () => {
    expect(withDistance(marked, IN_REACH).thrownFigure).toBe(true);
    expect(withDistance(marked, BESIDE).thrownFigure).toBe(false);
  });
});

describe('withDistance: the mode without the mark (#1916)', () => {
  it('takes the value of the entry of the chosen distance', () => {
    const target = {
      modeWithoutMark: 1,
      atDistance: [{ distance: 3, modeWithoutMark: 3 }],
    } as unknown as Parameters<typeof withDistance>[0];
    expect(withDistance(target, 3).modeWithoutMark).toBe(3);
  });
});
