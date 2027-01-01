import type { PreviewSpellAreaResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { AreaPick } from '../../core/combat/area-flow';
import { type Square, arrowStep, squareCenter } from '../../core/combat/combat-grid';
import type { Combatant } from '../../../gen/meurpg/play/v1/combat_pb';
import { squareIn } from '../combat-map/map-window';
import { standingSquares } from '../combat-map/space-box';
import {
  type AreaShape,
  areaSquares,
  beyondRange,
  cellsPath,
  rangeFromSpace,
  rangeFt,
  rotate,
  toward,
} from '../../core/combat/spell-area';
import { type Body, edgeSquare } from '../../core/combat/space';
import type { MapLayers } from '../../core/maps/layers';
import type { SquareWindow } from '../../core/maps/vision';
import { metersFixed } from '../../core/units';

/** Half a square: from a square's corner to its center, or to its side. */
const HALF = 0.5;
/** A length nearer than this to its caster, in squares, would sit on a token. */
const CLEAR_SPAN = 3;

/** Sides of a square when a big map is zoomed in on a wide screen; the first step fits the map to the screen. */
const CELL_PX_NEAR = 22;
const CELL_PX_CLOSE = 30;
const CELL_PX_CLOSEST = 40;
const CELL_PX_FINGER = 44;
export const ZOOM_CELLS = [null, CELL_PX_NEAR, CELL_PX_CLOSE, CELL_PX_CLOSEST] as const;
/** A map wider than this many squares gets the zoom: its squares are too small to tap at the screen's width. */
export const BIG_MAP_COLUMNS = 30;
/** The sides of a square a phone steps through over the whole map: at the largest a finger is sure of its square. */
export const PHONE_CELLS = [CELL_PX_NEAR, CELL_PX_CLOSE, CELL_PX_FINGER] as const;

/** The effective point of origin of a pick: the server's when it answered for it, else its own square; none for a direction. */
export function originOf(
  pick: AreaPick | null,
  answer: PreviewSpellAreaResponse | null,
): Square | null {
  if (pick?.kind !== 'point') {
    return null;
  }
  const o = answer?.origin;
  return o ? { col: o.col, row: o.row } : pick.square;
}

/** The square kept on the map, or in the window that stands for it (`from`: its first square). */
export function clampSquare(
  s: Square,
  columns: number,
  rows: number,
  from: Square = { col: 0, row: 0 },
): Square {
  return {
    col: Math.min(from.col + columns - 1, Math.max(from.col, s.col)),
    row: Math.min(from.row + rows - 1, Math.max(from.row, s.row)),
  };
}

/** The point the arrows move to: from the hover or the placed point, else from the caster (the corner if it is not on the map). */
export function movedPoint(
  from: AreaPick | null,
  caster: Square | null,
  step: { dc: number; dr: number },
  n: number,
  columns: number,
  rows: number,
  first?: Square,
): AreaPick {
  const base = from?.kind === 'point' ? from.square : (caster ?? { col: 0, row: 0 });
  return {
    kind: 'point',
    square: clampSquare(
      { col: base.col + step.dc * n, row: base.row + step.dr * n },
      columns,
      rows,
      first,
    ),
  };
}

/** The direction turned 45° (right and down clockwise, left and up the other way); east when none is chosen yet. */
export function turnedDirection(from: AreaPick | null, turn: number): AreaPick {
  const base = from?.kind === 'direction' ? from.direction : null;
  return { kind: 'direction', direction: base ? rotate(base, turn) : { dx: 1, dy: 0 } };
}

/** The dashed line from the caster (the square it holds nearest to the point) to the point, with its length ("7,5 m"), in
 * squares of the map: from centre to centre, or with `sides` from the side of one square to the side of the other, and then
 * the length of a line under 3 squares sits a square above both (below, on the first row), clear of their tokens. */
export function areaLine(
  caster: Square | null,
  origin: Square | null,
  columns: number,
  rows: number,
  sides = false,
  /** The first row the map shows. */
  first = 0,
) {
  if (!caster || !origin) {
    return null;
  }
  const a = squareCenter(caster, columns, rows);
  const b = squareCenter(origin, columns, rows);
  const span = Math.max(Math.abs(origin.col - caster.col), Math.abs(origin.row - caster.row));
  const cut = sides && span ? HALF / span : 0;
  const top = Math.min(caster.row, origin.row);
  const clear = top > first ? top - 1 : Math.max(caster.row, origin.row) + 1;
  return {
    x1: a.x + (b.x - a.x) * cut,
    y1: a.y + (b.y - a.y) * cut,
    x2: b.x - (b.x - a.x) * cut,
    y2: b.y - (b.y - a.y) * cut,
    label: metersFixed(rangeFt(caster, origin)),
    mx: (a.x + b.x) / 2,
    my: sides && span < CLEAR_SPAN ? ((clear + HALF) / rows) * 100 : (a.y + b.y) / 2,
  };
}

/** The diamond of a shape out of the caster: on the side of the square (`from`) the area leaves from, in percent of the map. */
export function edgeMarkOf(
  pick: AreaPick | null,
  from: Square | null,
  columns: number,
  rows: number,
) {
  if (pick?.kind !== 'direction' || !from) {
    return null;
  }
  return {
    x: ((from.col + HALF + pick.direction.dx * HALF) / columns) * 100,
    y: ((from.row + HALF + pick.direction.dy * HALF) / rows) * 100,
  };
}

/** The square under a pointer, on the map or on the window that stands for it. */
export function squareUnder(event: MouseEvent, view: SquareWindow): Square {
  return squareIn(view, event.currentTarget as HTMLElement, event);
}

/** What a key does in the "Centrar em…" list: the active option's new place, `'choose'` or `'close'`; `null` for a key it leaves alone. */
export function listMove(
  key: string,
  active: number,
  n: number,
): number | 'choose' | 'close' | null {
  switch (key) {
    case 'ArrowDown':
      return (active + 1) % n;
    case 'ArrowUp':
      return (active - 1 + n) % n;
    case 'Home':
      return 0;
    case 'End':
      return n - 1;
    case 'Enter':
    case ' ':
      return 'choose';
    case 'Escape':
      return 'close';
    default:
      return null;
  }
}

/** The square a shape out of the caster leaves from: the server's when it answered for this direction. */
export function leavesFrom(
  pick: AreaPick | null,
  body: Body | null,
  layers: MapLayers | null,
  answer: PreviewSpellAreaResponse | null,
): Square | null {
  if (pick?.kind !== 'direction' || !body) {
    return null;
  }
  const o = answer?.origin;
  return o ? { col: o.col, row: o.row } : edgeSquare(body, pick.direction, layers);
}

/** The browser's outline of an area at a pick (before the server answers): a point's sphere, cylinder or cube, or what a direction
 * cuts out from the square it leaves from. Nothing without a pick, or a direction without the caster on the map. */
export function outlineOf(
  pick: AreaPick | null,
  from: Square | null,
  area: AreaShape,
  columns: number,
  rows: number,
): Square[] {
  if (!pick) {
    return [];
  }
  if (pick.kind === 'point') {
    return areaSquares(area, { origin: pick.square }, columns, rows);
  }
  return from ? areaSquares(area, { caster: from, direction: pick.direction }, columns, rows) : [];
}

/** Shift and an arrow move five squares. */
const SHIFT_STEP = 5;

/** The pick an arrow key makes: a point moves a square (Shift: five), a direction turns 45°; `null` for any other key. */
export function arrowPick(
  event: Pick<KeyboardEvent, 'key' | 'shiftKey'>,
  from: AreaPick | null,
  caster: Square | null,
  isPoint: boolean,
  view: SquareWindow,
): AreaPick | null {
  const step = arrowStep(event.key);
  if (!step) {
    return null;
  }
  return isPoint
    ? movedPoint(from, caster, step, event.shiftKey ? SHIFT_STEP : 1, view.cols, view.rows, view)
    : turnedDirection(from, step.dc + step.dr);
}

/** A point farther from the nearest square the caster holds than the spell's range (0: no range). */
export function beyondReach(pick: AreaPick, held: readonly Square[], range: number): boolean {
  return pick.kind === 'point' && range > 0 && rangeFromSpace(held, pick.square) > range;
}

/** The pick a square makes: the square itself for a point, the direction toward it for a shape out of the caster. */
export function pickOf(square: Square, isPoint: boolean, caster: Square | null): AreaPick | null {
  if (isPoint) {
    return { kind: 'point', square };
  }
  const direction = caster ? toward(caster, square) : null;
  return direction ? { kind: 'direction', direction } : null;
}

/** Works out squares in a window's own numbering, so that they are cut at its sides and not at the grid's. */
export function inWindow(
  view: SquareWindow,
  from: readonly Square[],
  squares: (from: readonly Square[]) => readonly Square[],
): Square[] {
  const local = from.map((s) => ({ col: s.col - view.col, row: s.row - view.row }));
  return squares(local).map((s) => ({ col: s.col + view.col, row: s.row + view.row }));
}

/** The path over the squares beyond a point spell's range from the squares the caster holds; `''` with no range or no
 * caster on the map. */
export function beyondPath(held: readonly Square[], range: number, view: SquareWindow): string {
  const beyond = (from: readonly Square[]) => beyondRange(from, range, view.cols, view.rows);
  return held.length && range > 0 ? cellsPath(inWindow(view, held, beyond)) : '';
}

/** The squares the picker draws for a pick before or without the server's answer. With `ownSquare` (a sphere that has squares
 * near it) a point covers its own square alone. */
export function templateOf(
  pick: AreaPick | null,
  caster: Square | null,
  area: AreaShape,
  view: SquareWindow,
  ownSquare: boolean,
): readonly Square[] {
  if (!pick || (ownSquare && pick.kind === 'point')) {
    return pick?.kind === 'point' ? [pick.square] : [];
  }
  // The pick and the square it leaves from, in the window's numbering.
  const at = pick.kind === 'point' ? pick.square : caster;
  return inWindow(view, at ? [at] : [], ([local]) => {
    const moved = pick.kind === 'point' ? { ...pick, square: local } : pick;
    return outlineOf(moved, local ?? null, area, view.cols, view.rows);
  });
}

/** What the map draws of who stands where: a creature the players do not see counts for the master alone. */
export interface Standing {
  combatants(): readonly Combatant[];
  master(): boolean;
  columns(): number;
  rows(): number;
}

/** The tokens drawn on the map that hold any of the squares. */
export function tokensOn(squares: readonly Square[], on: Standing): readonly Combatant[] {
  return on
    .combatants()
    .filter(
      (c) =>
        c.placed &&
        (on.master() || !c.hidden) &&
        standingSquares(c, null, on.columns(), on.rows()).some((s) =>
          squares.some((at) => s.col === at.col && s.row === at.row),
        ),
    );
}

/** A token drawn on the map holds the square. */
export function holdsToken(at: Square | null, on: Standing): boolean {
  return !!at && tokensOn([at], on).length > 0;
}
