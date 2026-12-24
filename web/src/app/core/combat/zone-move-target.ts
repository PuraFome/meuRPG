/** Where `MoveSpellZone` takes a zone: a square of the map; without one, who is in the new area, or for the sphere the
 * creature it hits (`''` for nobody). */
export type ZoneMoveTarget =
  | { readonly col: number; readonly row: number }
  | readonly string[]
  | { readonly rammedId: string };

/** The target as the request carries it, and as the idempotency key reads it (the same people in any order are one move). */
export function zoneMoveTarget(to: ZoneMoveTarget) {
  if ('col' in to) {
    const origin = { col: to.col, row: to.row };
    return { body: { origin }, print: [to.col, to.row] };
  }
  if ('rammedId' in to) {
    return { body: { rammedId: to.rammedId }, print: ['rammed', to.rammedId] };
  }
  return { body: { combatantIds: [...to] }, print: ['list', [...to].sort().join(',')] };
}
