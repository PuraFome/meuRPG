import type { AreaPlacement } from '../../../gen/meurpg/play/v1/combat_pb';
import type { AreaPick } from '../../core/combat/area-flow';
import { beforeHint, nearBeforeHint, placedHint } from '../../core/combat/area-text';
import type { AreaShape } from '../../core/combat/spell-area';
import { type WallChoice, wallHint } from '../../core/combat/spell-wall';

/** The sentence over the map: what to do before a place is picked, and what is picked once it is. */
export function mapHint(
  pick: AreaPick | null,
  at: {
    readonly placement: AreaPlacement;
    readonly area: AreaShape;
    readonly wall: WallChoice | null;
    /** A sphere with squares near it takes a free square: its hint says so, with the range. */
    readonly nearFt: number;
    readonly rangeFt: number;
    /** How far the picked point is from the caster. */
    readonly distanceFt: number;
    /** A phone, where a finger taps and a drag pans the map. */
    readonly touch: boolean;
  },
): string {
  if (at.wall) {
    return wallHint(at.wall, !!pick, at.touch);
  }
  if (!pick) {
    return at.nearFt > 0 ? nearBeforeHint(at.rangeFt) : beforeHint(at.placement, at.area, at.touch);
  }
  return placedHint(at.placement, at.distanceFt, pick.kind === 'direction' ? pick.direction : null);
}
