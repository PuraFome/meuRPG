import type { Combatant } from '../../../gen/meurpg/play/v1/combat_pb';
import { hitPointsAfter } from './attack-flow';

/** Hit points as a pair. */
export interface Pool {
  readonly current: number;
  readonly max: number;
}

/**
 * The hit points the combat plays with (boards 584-02, 584-04, 584-05): a druid in a Wild Shape form is the form's pool, in the
 * order, on the cards and on the turn; its own come back when the form ends. `null` when the viewer has no numbers (RN-20).
 */
export function combatPool(c: Combatant): Pool | null {
  if (c.wildShapeHitPointsMax !== undefined && c.wildShapeHitPointsCurrent !== undefined) {
    return { current: c.wildShapeHitPointsCurrent, max: c.wildShapeHitPointsMax };
  }
  return c.hitPointsMax === undefined
    ? null
    : { current: c.hitPointsCurrent ?? c.hitPointsMax, max: c.hitPointsMax };
}

/** The druid's own hit points while it is in a form ("a Sálvia tem 27 de 27"); `null` out of one, or without numbers. */
export function ownPool(c: Combatant): Pool | null {
  return c.wildShapeHitPointsMax !== undefined && c.hitPointsMax !== undefined
    ? { current: c.hitPointsCurrent ?? c.hitPointsMax, max: c.hitPointsMax }
    : null;
}

/** The pool of a player's own vitals: the form's while in one. */
export function vitalsPool(v: {
  readonly hitPointsCurrent: number;
  readonly hitPointsMax: number;
  readonly wildShape?: {
    readonly hitPointsCurrent: number;
    readonly hitPointsMax: number;
  } | null;
}): Pool {
  return v.wildShape
    ? { current: v.wildShape.hitPointsCurrent, max: v.wildShape.hitPointsMax }
    : { current: v.hitPointsCurrent, max: v.hitPointsMax };
}

/** The beast's and the druid's own hit points after a damage: temporary ones first, then the beast's; what it cannot
 * take passes to the druid (SRD 5.1, "Wild Shape"). */
export function damagedInForm(
  beast: number,
  own: number,
  temporary: number,
  amount: number,
): { readonly beast: number; readonly own: number } {
  const over = Math.max(0, amount - temporary - beast);
  return { beast: hitPointsAfter(beast, temporary, amount), own: hitPointsAfter(own, 0, over) };
}
