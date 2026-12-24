import type { PreviewSpellAreaResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { Square } from '../../core/combat/combat-grid';
import { cellsPath, outlinePath, sameSquare } from '../../core/combat/spell-area';
import { metersText } from '../../core/units';

/** The squares near a placed sphere, as the picker draws them and names them in its legend: `fill` and `edge` are empty with none to draw. */
export interface NearPaths {
  /** The near squares but the sphere's own. */
  readonly fill: string;
  /** One outline around the near squares and the sphere's own. */
  readonly edge: string;
  /** The legend's words ("A até 1,5 m da esfera"), with an answer or without one: a legend that grows moves the map. */
  readonly name: string;
}

/** `preview` is the server's answer for the place on the map (`null` while the map shows another one), `own` the area's squares. */
export function nearPaths(
  preview: Pick<PreviewSpellAreaResponse, 'nearSquares'> | null,
  own: readonly Square[],
  nearFt: number,
): NearPaths {
  const near = (nearFt > 0 ? (preview?.nearSquares ?? []) : [])
    .filter((n) => !own.some((o) => sameSquare(o, n)))
    .map((n) => ({ col: n.col, row: n.row }));
  const name = nearFt > 0 ? `A até ${metersText(nearFt)} da esfera` : '';
  return near.length === 0
    ? { fill: '', edge: '', name }
    : { fill: cellsPath(near), edge: outlinePath([...own, ...near]), name };
}
