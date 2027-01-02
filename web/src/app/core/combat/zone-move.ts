import { SpellAreaShape } from '../../../gen/meurpg/rules/v1/rules_pb';
import { type SpellZone, SpellZoneMovement } from '../../../gen/meurpg/play/v1/combat_pb';
import { article } from '../format/article';
import { squareCount } from '../maps/vision';
import { distanceText, metersFixed, metersText } from '../units';
import type { Square } from './combat-grid';
import { centered, rangeFt, sphereSquares } from './spell-area';

export interface ZoneMovePreview {
  /** The squares the area would cover around the chosen square (empty for a shape that is not centered). */
  readonly squares: readonly Square[];
  /** From the zone's current origin to the chosen square, in feet. */
  readonly distanceFt: number;
  /** "4,5 m · 3 quadrados". */
  readonly text: string;
  readonly inRange: boolean;
  /** Past the range for someone the range holds: the square cannot be confirmed. */
  readonly refused: boolean;
  /** How far past the range, in feet; 0 when in range. */
  readonly missingFt: number;
  /** Always false: the preview is the open-floor shape. No wall cuts it here (only Flaming Sphere asks the server first); the
   * server cuts the area when the move is confirmed and the map then draws its squares. */
  readonly wallCut: false;
}

/** The part of the turn a zone moved by hand costs, as its movement says; `null` for one that is not moved by hand. */
export function zoneMoveCost(zone: Pick<SpellZone, 'movement'>): 'action' | 'bonus' | null {
  if (zone.movement === SpellZoneMovement.ACTION) {
    return 'action';
  }
  return zone.movement === SpellZoneMovement.BONUS_ACTION ? 'bonus' : null;
}

/** "Mover o Raio Lunar": the name of the move, on the turn's row and on the sheet. */
export function zoneMoveTitle(spellName: string): string {
  return spellName ? `Mover ${article(spellName)} ${spellName}` : 'Mover a zona';
}

/** Who the range of a move holds. */
export interface ZoneMoveLimit {
  /** The range in feet; 0 holds nobody to any (the master's own move). */
  readonly rangeFt: number;
  /** The master acting for the caster may pick past it: the server warns him. */
  readonly warnsBeyond?: boolean;
}

/** What moving `zone` to `to` would look like, drawn by the browser alone. Sphere and cylinder only (the zones that
 * move by an action are Moonbeam's cylinder): the other shapes have no preview squares. */
export function zoneMovePreview(
  zone: SpellZone,
  to: Square,
  limit: ZoneMoveLimit,
): ZoneMovePreview {
  const from = zone.origin ?? to;
  const distanceFt = rangeFt(from, to);
  const missingFt = limit.rangeFt > 0 ? Math.max(0, distanceFt - limit.rangeFt) : 0;
  const drawn = centered(zone.shape) && zone.shape !== SpellAreaShape.UNSPECIFIED;
  return {
    squares: drawn ? sphereSquares(to, zone.sizeFt) : [],
    distanceFt,
    text: distanceText(distanceFt),
    inRange: missingFt === 0,
    refused: missingFt > 0 && !limit.warnsBeyond,
    missingFt,
    wallCut: false,
  };
}

/** The refusal of a square past the range, in the words of the server's `TARGET_OUT_OF_REACH`. */
export function zoneOutOfReach(missingFt: number, limitFt: number, subject = 'a área'): string {
  return `Longe demais: ${subject} anda até ${metersText(limitFt)} do ponto atual. Faltam ${metersText(missingFt)}.`;
}

/** What a chosen square says about the range: nothing where no range holds, else "Dentro do alcance" or the refusal. */
export function zoneRangeText(preview: ZoneMovePreview, limitFt: number, subject?: string): string {
  if (limitFt <= 0) {
    return '';
  }
  if (preview.inRange) {
    return `Dentro do alcance, até ${metersText(limitFt)}.`;
  }
  return preview.refused ? zoneOutOfReach(preview.missingFt, limitFt, subject) : '';
}

/** What the live region says of a chosen square: where it is, how far and whether it can be used. */
export function zoneSquareSpoken(
  square: Square,
  preview: ZoneMovePreview,
  view: Square | null = null,
): string {
  const { col, row } = squareCount(square, view);
  const place = `Coluna ${col}, linha ${row}, a ${metersFixed(preview.distanceFt)}.`;
  return preview.refused ? `${place} Longe demais.` : `${place} Escolhido.`;
}
