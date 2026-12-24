import type { PreviewSpellAreaResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { Square } from '../../core/combat/combat-grid';
import { cellsPath, outlinePath, sameSquare } from '../../core/combat/spell-area';
import { metersText } from '../../core/units';

/** The squares near a placed sphere, as the picker draws them and names them in its legend; all empty with none to draw. */
export interface NearPaths {
  /** The near squares but the sphere's own. */
  readonly fill: string;
  /** One outline around the near squares and the sphere's own. */
  readonly edge: string;
  /** The legend's words ("A até 1,5 m da esfera"). */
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
  if (near.length === 0) {
    return { fill: '', edge: '', name: '' };
  }
  return {
    fill: cellsPath(near),
    edge: outlinePath([...own, ...near]),
    name: `A até ${metersText(nearFt)} da esfera`,
  };
}
