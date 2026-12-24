import { type Combatant, CoverDegree } from '../../../../../gen/meurpg/play/v1/combat_pb';

/**
 * What the master changed in "Onde está", and nothing else: the names he ticked, the names he unticked and the cover he chose.
 * The editor shows, and "Salvar" sends, what the server says now with these on top, so a mark an attack or a movement
 * changes while the editor is open is followed, and only the master's own changes stay over it.
 */
export interface WhereChanges {
  /** `null` while he has not chosen one: the cover follows the server's. */
  readonly cover: CoverDegree | null;
  readonly added: ReadonlySet<string>;
  readonly removed: ReadonlySet<string>;
}

export const NO_CHANGES: WhereChanges = { cover: null, added: new Set(), removed: new Set() };

export function coverOf(c: Combatant): CoverDegree {
  return c.coverMark === CoverDegree.UNSPECIFIED ? CoverDegree.NONE : c.coverMark;
}

/** Who stands beside `c` with the changes on it. */
export function tickedOf(c: Combatant, changes: WhereChanges): ReadonlySet<string> {
  const ticked = new Set(c.besideIds.filter((id) => !changes.removed.has(id)));
  changes.added.forEach((id) => ticked.add(id));
  return ticked;
}

/** A tap on a name: back to what the server says, it is no change. */
export function withTick(
  changes: WhereChanges,
  c: Combatant,
  id: string,
  on: boolean,
): WhereChanges {
  const added = new Set(changes.added);
  const removed = new Set(changes.removed);
  added.delete(id);
  removed.delete(id);
  if (on !== c.besideIds.includes(id)) {
    (on ? added : removed).add(id);
  }
  return { ...changes, added, removed };
}

export function withCover(changes: WhereChanges, c: Combatant, cover: CoverDegree): WhereChanges {
  return { ...changes, cover: cover === coverOf(c) ? null : cover };
}

/** A name that left the list (fallen, gone) falls out of the changes, and does not come back with it. */
export function keptFor(changes: WhereChanges, ids: readonly string[]): WhereChanges {
  const listed = new Set(ids);
  const kept = (set: ReadonlySet<string>) => new Set([...set].filter((id) => listed.has(id)));
  return { ...changes, added: kept(changes.added), removed: kept(changes.removed) };
}
