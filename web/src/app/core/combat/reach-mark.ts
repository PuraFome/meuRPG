/**
 * How far a target is in a combat without a map, as the screens ask it: the distance row of an attack or of a spell that rolls to
 * hit (#1165, `distanceRow`), and the mark "beyond reach" of a spell that makes no attack roll (#1475, SRD 5.1, Spellcasting,
 * Range). The server reads that mark only where the distance is unknown and refuses a target marked beyond (TARGET_OUT_OF_REACH).
 */

import {
  AttackDistance,
  type AttackDistanceOption,
  type TargetInReach,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { type Attack, DamageFigureKind } from '../../../gen/meurpg/rules/v1/rules_pb';
import { metersText } from '../units';
import { asThrown, figureDice } from './attack-figures';

/** The spell's range, for the words of the mark: Touch says "a mais de 1,5 m"; `null` asks nothing. */
export type ReachAsk = 'touch' | 'ranged' | null;

/** Touch spell made Distant: 30 ft, 9 m (SRD 5.1, Metamagic, Distant Spell). */
const DISTANT_TOUCH_WORDS = 'A mais de 9 m';

/** The two choices of one target's mark: the default, within reach, and beyond it. With Distant Spell (`distant`) the reach is
 * the doubled one: a touch spell says 9 m; a ranged spell keeps "Além do alcance", which is the cast's own reach. */
export function reachChoices(
  ask: 'touch' | 'ranged',
  distant = false,
): { value: boolean; label: string }[] {
  const touch = distant ? DISTANT_TOUCH_WORDS : 'A mais de 1,5 m';
  return [
    { value: false, label: 'Ao alcance' },
    { value: true, label: ask === 'touch' ? touch : 'Além do alcance' },
  ];
}

/** The name of a target's mark group. */
export function reachLabel(name: string): string {
  return `Distância de ${name}`;
}

/** The ids marked beyond reach after a target's mark changes. */
export function withMark(marks: readonly string[], id: string, beyond: boolean): string[] {
  const rest = marks.filter((m) => m !== id);
  return beyond ? [...rest, id] : rest;
}

const { BESIDE, IN_REACH, LONG, BEYOND } = AttackDistance;
const BESIDE_FT = 5; // as play/distance's besideFt

const CHIPS = new Map<AttackDistance, string>([
  [BESIDE, 'Junto (1,5\u00a0m)'],
  [IN_REACH, 'Ao alcance'],
  [LONG, 'Longe'],
  [BEYOND, 'Além do alcance'],
]);

/** How the lines word the attack: a ranged one, a thrown melee weapon, or neither (a reach past 5 ft, a touch). */
export interface DistanceAttack {
  readonly ranged: boolean;
  readonly thrownMelee: boolean;
  /** The melee reach the attack's line says (`Attack.reach_ft`, 0 for the usual 5 ft). */
  readonly reachFt?: number;
}

/** Thrown as the server reads it (play's shapeOfAttack): a melee attack whose long range passes its reach, marked or not. */
export function distanceAttackOf(a: {
  readonly melee: boolean;
  readonly longRangeFt: number;
  readonly reachFt: number;
}): DistanceAttack {
  const thrownMelee = a.melee && a.longRangeFt > Math.max(BESIDE_FT, a.reachFt);
  return { thrownMelee, ranged: !a.melee, reachFt: a.reachFt };
}

/** How far one target is, as a sheet of a combat without a map draws it (#1165): the chips, the choice and its line. */
export interface DistanceRow {
  /** What the request says. */
  readonly value: AttackDistance;
  readonly chips: readonly { readonly value: AttackDistance; readonly label: string }[];
  /** A player whose target is beside them: the sentence takes the chips' place. */
  readonly together: boolean;
  readonly line: string;
  readonly mark: '' | 'block' | 'gavel';
  /** A player's choice the attack does not reach: nothing is rolled. */
  readonly refused: boolean;
  /** From how many feet the choice is beyond the range; `null` for any other choice. */
  readonly beyondFt: number | null;
  /** The line says the dice of the throw, so the line of the figure under the attack must not say them again. */
  readonly saysThrow: boolean;
}

/** The dice an attack with a thrown figure says on its line (#1034): the melee ones beside, both of a throw within reach. */
interface LineDice {
  readonly melee: string;
  readonly thrown: string;
}

/** `null` for an attack with no thrown figure. `thrown` is `''` when this distance is no throw or changes no dice. */
function lineDice(figured: Attack | null | undefined, thrown: boolean): LineDice | null {
  if (figured?.appFigure?.kind !== DamageFigureKind.THROWN) {
    return null;
  }
  const dice = asThrown(figured, thrown).damage;
  return {
    melee: figureDice(figured.damage),
    thrown: dice === figured.damage ? '' : figureDice(dice),
  };
}

function inReachLine(to: string, thrown: string, dice: LineDice | null): string {
  return dice?.thrown
    ? `Até ${to}${thrown}: ${dice.thrown} no lugar de ${dice.melee}.`
    : `Até ${to}${thrown}.`;
}

function lineOf(
  option: AttackDistanceOption,
  attack: DistanceAttack,
  master: boolean,
  dice: LineDice | null,
): string {
  const from = metersText(option.fromFt);
  const to = metersText(option.toFt);
  const thrown = attack.thrownMelee ? ', arremessada' : '';
  switch (option.distance) {
    case BESIDE:
      if (attack.thrownMelee) {
        const said = dice ? ` ${dice.melee}.` : '';
        return `A até ${to}: corpo a corpo, sem arremessar.${said}`;
      }
      return attack.ranged
        ? `A até ${to}: atirar com um inimigo junto tem desvantagem.`
        : `A até ${to}.`;
    case IN_REACH:
      return inReachLine(to, thrown, dice);
    case LONG:
      return `De ${from} a ${to}${thrown}: desvantagem.`;
    default:
      return master
        ? 'Além do alcance. O app avisa antes de rolar.'
        : `Mais de ${from}: o ataque não chega.`;
  }
}

/**
 * The row of one target, or `null` when there is nothing to say: on a map, and for an attack made from beside alone. The chips are
 * the target's entries (`at_distance`) in the order of the attack's `distances`. It opens beside when the two already are, else
 * beside for a thrown melee weapon of 1,5 m reach, else within reach; `picked` holds while it is one of the chips.
 */
export function distanceRow(i: {
  readonly distances: readonly AttackDistanceOption[];
  readonly target: Pick<TargetInReach, 'atDistance' | 'beside'> | null | undefined;
  readonly attack: DistanceAttack;
  readonly master: boolean;
  readonly picked: AttackDistance | null | undefined;
  /** The attack with the figure chosen, for the dice the line says; left out by the screens that show none. */
  readonly figured?: Attack | null;
}): DistanceRow | null {
  const entries = new Set((i.target?.atDistance ?? []).map((e) => e.distance));
  if (i.distances.length === 0 || entries.size === 0) {
    return null;
  }
  if (!i.master && i.target?.beside) {
    return TOGETHER;
  }
  const options = i.distances.filter((o) => entries.has(o.distance));
  const option = chosenOption(options, i);
  return option ? rowOf(options, option, i) : null;
}

const TOGETHER: DistanceRow = {
  value: BESIDE,
  chips: [],
  together: true,
  line: '',
  mark: '',
  refused: false,
  beyondFt: null,
  saysThrow: false,
};

/** The one picked while it is a chip, else the one the row opens on. */
function chosenOption(
  options: readonly AttackDistanceOption[],
  i: Parameters<typeof distanceRow>[0],
): AttackDistanceOption | undefined {
  const near = i.attack.thrownMelee && (i.attack.reachFt ?? 0) <= BESIDE_FT; // play/distance's byNature
  const open = i.target?.beside || near ? BESIDE : IN_REACH;
  const find = (d: AttackDistance | null | undefined) => options.find((o) => o.distance === d);
  return find(i.picked) ?? find(open) ?? find(IN_REACH) ?? options[0];
}

function rowOf(
  options: readonly AttackDistanceOption[],
  option: AttackDistanceOption,
  i: Parameters<typeof distanceRow>[0],
): DistanceRow {
  const beyond = option.distance === BEYOND;
  const entry = i.target?.atDistance.find((e) => e.distance === option.distance);
  const dice = lineDice(i.figured, !!entry?.thrownFigure);
  return {
    value: option.distance,
    chips: options.map((o) => ({ value: o.distance, label: CHIPS.get(o.distance) ?? '' })),
    together: false,
    line: lineOf(option, i.attack, i.master, dice),
    mark: beyond ? (i.master ? 'gavel' : 'block') : '',
    refused: beyond && !i.master,
    beyondFt: beyond ? option.fromFt : null,
    saysThrow: option.distance === IN_REACH && !!dice?.thrown,
  };
}

/** The id of a target's line in a list of several rows. */
export function distanceLineId(targetId: string, prefix = ''): string {
  return `${prefix ? `${prefix}-` : ''}distance-line-${targetId}`;
}

/** The target as it is rolled from `distance`: the mode, the sources and the critical of that entry. */
export function withDistance<T extends TargetInReach>(
  target: T,
  distance: AttackDistance | null | undefined,
): T {
  const entry = target.atDistance?.find((e) => e.distance === distance);
  return entry
    ? {
        ...target,
        rollMode: entry.rollMode,
        sources: entry.sources,
        criticalOnHit: entry.criticalOnHit,
        modeWithoutMark: entry.modeWithoutMark,
        thrownFigure: entry.thrownFigure,
      }
    : target;
}
