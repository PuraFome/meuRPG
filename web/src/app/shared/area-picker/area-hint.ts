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
    /** The window: whether a finger picks, and how many steps its zoom has (none where the map cannot pan). */
    readonly screen?: { touch(): boolean; last(): number };
  },
): string {
  const touch = !!at.screen?.touch();
  if (at.wall) {
    return wallHint(at.wall, !!pick, touch);
  }
  if (!pick) {
    const hint =
      at.nearFt > 0 ? nearBeforeHint(at.rangeFt) : beforeHint(at.placement, at.area, touch);
    return at.screen?.last() ? hint : hint.replace('; arraste para mover o mapa', '');
  }
  return placedHint(at.placement, at.distanceFt, pick.kind === 'direction' ? pick.direction : null);
}
