import type { Combatant, Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type Square, stepSquare } from '../../../../core/combat/combat-grid';
import type { SquareVerdict } from '../../../../core/combat/move-plan';
import { clampCorner, spaceSide } from '../../../../core/combat/space';
import { chosenSpace } from '../../../../core/combat/space-choice';
import type { MapLayers } from '../../../../core/maps/layers';
import type { Chosen } from '../../../../shared/combat-map/combat-map';

/** The frame of the square chosen, with the outline of the whole space when the mover takes more than one square. */
export function spaceFrame(
  frame: Chosen | null,
  mover: Combatant | null | undefined,
  encounter: Encounter,
  layers: MapLayers,
  verdict: SquareVerdict | null,
): Chosen | null {
  if (!frame || !mover) {
    return frame;
  }
  const space = chosenSpace({
    mover,
    at: frame.square,
    columns: encounter.gridColumns,
    rows: encounter.gridRows,
    layers,
    combatants: encounter.combatants,
    refused: frame.refused,
    squeezes: verdict?.kind === 'ok' ? verdict.square.endsSqueezed : null,
  });
  return space ? { ...frame, space } : frame;
}

/** One square from `from` with an arrow: the space of a big mover stops at the edge. */
export function nudged(
  mover: Combatant | null | undefined,
  from: Square,
  key: string,
  { gridColumns, gridRows }: Encounter,
): Square {
  const next = stepSquare(from, key, gridColumns, gridRows);
  return clampCorner(next, mover ? spaceSide(mover) : 1, gridColumns, gridRows);
}
