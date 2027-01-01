import {
  type AttackDistance,
  type Encounter,
  type GetTurnOptionsResponse,
  type ReadiedAction,
  ReadiedKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../gen/meurpg/rules/v1/rules_pb';
import { targetOrder } from './attack-flow';
import { stateWord } from './combat-view';
import { isTheatre } from './theatre';
import { type ReadiedTargetRow, readiedLegend, readiedTargetRows } from './reaction-readied';
import { type ReleasePlan, heldTargetsOf, releasePlan } from './readied-release';
import { type DistanceRow, distanceAttackOf, distanceRow } from './reach-mark';

/**
 * Who a readied attack or spell is aimed at when its window is answered (#582): read from the readier's own turn options and the
 * combat, the same for the readier's prompt and the master's queue. The server decides what can be aimed at.
 */

/** What the creatures list asks of the one who answers: `loading` and `failed` are about reading it. */
export type AimNeed = 'loading' | 'required' | 'optional' | 'failed';

export interface ReadiedAim {
  readonly need: AimNeed;
  readonly rows: readonly ReadiedTargetRow[];
  readonly legend: string;
  /** The creature named at Ready when it can be aimed at now, else `null`. */
  readonly chosen: string | null;
  /** A held spell the server lists the targets of: what its window asks (darts, creatures), in place of the list above. */
  readonly plan: ReleasePlan | null;
}

/** What a melee attack reaches when it says nothing, in feet. */
const MELEE_REACH_FT = 5;

/** How far the attack may be aimed: its long range when it has one (a thrown weapon, a bow), else its melee reach. */
function attackReachFt(a: Attack): number {
  if (a.longRangeFt > 0) {
    return a.longRangeFt;
  }
  return a.melee ? Math.max(MELEE_REACH_FT, a.reachFt) : a.rangeFt;
}

/**
 * The creatures a spell that is not an attack may name when the server lists no targets for it: everyone in the combat. The server lists
 * a held spell's targets while its row waits, so this is the fallback. A spell the options list as an attack `harms` (a
 * cantrip with a saving throw); of any other they say nothing, and the own side comes first.
 */
function spellRows(
  e: Encounter | null,
  reactorId: string,
  named: string,
  harms: boolean,
): ReadiedTargetRow[] {
  const all = e?.combatants ?? [];
  const reactor = all.find((c) => c.id === reactorId);
  return (reactor ? targetOrder(all, reactor.side, harms) : all).map((c) => ({
    id: c.id,
    title: c.label,
    sub: [
      c.id === reactorId ? 'Você mesmo' : '',
      c.id === named ? 'O alvo que você disse' : '',
      stateWord(c.state, c.label),
    ]
      .filter(Boolean)
      .join(' · '),
    blocked: '',
  }));
}

/** The distance picked for each target of the window's list; a target left out follows the one it opens on. */
export type AimPicks = Readonly<Record<string, AttackDistance>>;

/** The distances of the window's targets by id, without a map (empty on one): an attack's list, else a held spell's. */
export function readiedDistances(
  res: GetTurnOptionsResponse,
  r: ReadiedAction,
  master: boolean,
  picked: AimPicks,
): ReadonlyMap<string, DistanceRow> {
  const aimed = res.attackTargets.find((x) => x.attackKey === r.actionKey);
  const attack = res.options?.attacks.find((a) => a.attack?.key === r.actionKey)?.attack;
  const list = aimed ?? heldTargetsOf(res, r);
  // Only a spell that rolls to hit lists distances without being in the attacks' list.
  const how = aimed && attack ? distanceAttackOf(attack) : { ranged: true, thrownMelee: false };
  const rows = new Map<string, DistanceRow>();
  for (const target of list?.targets ?? []) {
    const row = distanceRow({
      distances: list?.distances ?? [],
      target,
      attack: how,
      master,
      picked: picked[target.combatantId],
    });
    if (row) {
      rows.set(target.combatantId, row);
    }
  }
  return rows;
}

/** The aim of the window's row: an attack (or a cantrip released as one) needs a creature, any other spell may name one. */
export function readiedAim(
  res: GetTurnOptionsResponse,
  r: ReadiedAction,
  e: Encounter | null,
  reactorId: string,
  master = false,
): ReadiedAim {
  const named = r.targetCombatantId;
  // Only an attack that rolls to hit has a list of targets: a cantrip with a saving throw is released as a spell.
  const aimed = res.attackTargets.find((x) => x.attackKey === r.actionKey);
  if (r.kind === ReadiedKind.ATTACK || aimed) {
    const attack = res.options?.attacks.find((a) => a.attack?.key === r.actionKey)?.attack;
    const rows = readiedTargetRows(
      aimed?.targets ?? [],
      named,
      attack ? attackReachFt(attack) : MELEE_REACH_FT,
      master,
    );
    const mine = rows.find((x) => x.id === named && !x.blocked && !x.warn);
    return {
      need: 'required',
      rows,
      legend: readiedLegend(rows),
      chosen: mine ? named : null,
      plan: null,
    };
  }
  const plan = releasePlan(res, r, reactorId, !isTheatre(e), master);
  if (plan) {
    return { need: 'optional', rows: [], legend: '', chosen: null, plan };
  }
  const harms = !!res.options?.attacks.some((a) => a.attack?.key === r.actionKey);
  const rows = spellRows(e, reactorId, named, harms);
  const mine = rows.find((x) => x.id === named);
  return {
    need: 'optional',
    rows,
    legend: 'Em quem (opcional)',
    chosen: mine ? named : null,
    plan: null,
  };
}
