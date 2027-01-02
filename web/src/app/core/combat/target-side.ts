import {
  type Combatant,
  CombatantKind,
  type TargetInReach,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { isHostile, targetOrder } from './attack-flow';
import type { SpellKind } from './cast-flow-text';
import { ofSubject } from './undo-words';

/** What a row of that side says of itself; the first one carries the heading. */
export interface Sided {
  readonly ofSide?: string;
  readonly head?: string;
}

/** "do Goblin 1", "da Aranha", "de Brisa". */
const ofWho = (c: Combatant): string =>
  ofSubject({ name: c.label, player: c.kind === CombatantKind.PLAYER });

/** A spell that rolls to hit, asks a save or throws darts harms, whoever its list holds. */
export function harmsKind(kind: SpellKind): boolean {
  return kind === 'attack' || kind === 'save' || kind === 'darts';
}

/** A list filtered from told rows: the heading goes on the first of the attacker's side that stayed. */
export function headed<T extends Sided>(rows: readonly T[]): T[] {
  const first = rows.find((r) => r.ofSide);
  return rows.map((r) => ({ ...r, head: r === first ? `D${r.ofSide!.slice(1)}` : undefined }));
}

/**
 * The attacker's own side among the creatures offered, and the heading that says so. Told from who attacks, never from who
 * reads. `null` for what helps: the server lists the other side first for what harms (`attacks` for an attack, which harms
 * whatever the list holds). `master` reads whose side it is.
 */
function targetSide(
  all: readonly Combatant[],
  attackerId: string,
  offered: readonly string[],
  master: boolean,
  attacks: boolean,
): { readonly own: ReadonlySet<string>; readonly heading: string } | null {
  const who = all.find((c) => c.id === attackerId);
  const first = all.find((c) => c.id === offered[0]);
  if (!who || !(attacks || (first && isHostile(who.side, first.side)))) {
    return null;
  }
  const own = all.filter((c) => offered.includes(c.id) && !isHostile(who.side, c.side));
  return {
    own: new Set(own.map((c) => c.id)),
    heading: master ? `Do lado ${ofWho(who)}` : 'Do seu lado',
  };
}

/** The rows with the other side first, then the attacker's own with its side told. `foe` says whether the action harms. */
export function toldSide<T extends { readonly id: string }>(
  rows: readonly T[],
  all: readonly Combatant[],
  attackerId: string,
  master: boolean,
  attacks = false,
): { readonly rows: (T & Sided)[]; readonly foe: boolean } {
  const ids = rows.map((r) => r.id);
  const side = targetSide(all, attackerId, ids, master, attacks);
  if (!side) {
    return { rows: [...rows], foe: attacks };
  }
  const ofSide = `d${side.heading.slice(1)}`;
  const mine = rows
    .filter((r) => side.own.has(r.id))
    .map((r, i) => ({ ...r, ofSide, ...(i ? {} : { head: side.heading }) }));
  return { rows: [...rows.filter((r) => !side.own.has(r.id)), ...mine], foe: true };
}

/** The two halves of told rows, for a list that groups its own side. */
export function bySide<T extends Sided>(rows: readonly T[]) {
  return { others: rows.filter((r) => !r.ofSide), own: rows.filter((r) => r.ofSide) };
}

/** Everyone but the attacker, told from its side, as the master reads a list the web builds. */
export function toldTargets(all: readonly Combatant[], attackerId: string) {
  return toldSide(targetOrder(all, attackerId, true), all, attackerId, true, true).rows;
}

/** What the master's map draws of a monster's attack: who is ringed, who is dimmed, and the legend of the ring. */
export interface MapAim {
  readonly ring: ReadonlySet<string>;
  readonly dim: ReadonlySet<string>;
  readonly legend: string;
}

/** Open, the other side in reach is ringed and who is out of it dimmed; closed, the target in force alone. */
export function mapAim(
  all: readonly Combatant[],
  attackerId: string,
  targets: readonly TargetInReach[],
  targetId: string,
  open: boolean,
): MapAim | null {
  const who = all.find((c) => c.id === attackerId);
  if (!who || !targetId) {
    return null;
  }
  const near = (t: TargetInReach) => !t.tooFar && !t.untargetable;
  const ids = (list: readonly TargetInReach[]) => new Set(list.map((t) => t.combatantId));
  const offered = targets.map((t) => t.combatantId);
  const own = targetSide(all, attackerId, offered, true, true)!.own;
  return open
    ? {
        ring: ids(targets.filter((t) => near(t) && !own.has(t.combatantId))),
        dim: ids(targets.filter((t) => !near(t))),
        legend: `Alvo ao alcance ${ofWho(who)}`,
      }
    : { ring: new Set([targetId]), dim: new Set(), legend: `Alvo ${ofWho(who)}` };
}
