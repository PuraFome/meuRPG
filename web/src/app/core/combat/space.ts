import { type Combatant, EncounterBlockedReason } from '../../../gen/meurpg/play/v1/combat_pb';
import type { MapLayers } from '../maps/layers';
import type { Square } from './combat-grid';

/**
 * The space of a creature on the grid: the block of squares it takes, and what the page can say of a place before it asks
 * the server (which decides). It judges from what the page has: the map's layers, the edge and the creatures it sees.
 */

/** The side of a creature's space in squares, as the server says it (it sends none for one square). */
export function spaceSide(c: Pick<Combatant, 'spaceSquares'>): number {
  return Math.max(1, c.spaceSquares);
}

/** The squares of a block of `side` from its top-left square, in reading order. */
export function blockSquares(at: Square, side: number): Square[] {
  return Array.from({ length: side * side }, (_, i) => ({
    col: at.col + (i % side),
    row: at.row + Math.floor(i / side),
  }));
}

/** The squares a standing creature holds: its block, or less while it squeezes. */
export function heldSquares(c: Combatant): Square[] {
  return c.squeezed && c.squeezedSquares.length > 0
    ? c.squeezedSquares.map((s) => ({ col: s.col, row: s.row }))
    : blockSquares({ col: c.col, row: c.row }, spaceSide(c));
}

/** The top-left square pulled back so that the whole space is on the map. */
export function clampCorner(at: Square, side: number, columns: number, rows: number): Square {
  return {
    col: Math.max(0, Math.min(at.col, columns - side)),
    row: Math.max(0, Math.min(at.row, rows - side)),
  };
}

export type SpaceState = 'free' | 'edge' | 'taken' | 'wall' | 'offMap' | 'squeezed';

export interface SpaceJudgement {
  readonly state: SpaceState;
  readonly at: Square;
  readonly side: number;
  /** The squares the creature would hold there. */
  readonly held: readonly Square[];
  /** The squares in the way: the walls, the shared ones, or those a squeeze leaves out. */
  readonly blocked: readonly Square[];
  /** The creatures in the way, by name, in combat order. */
  readonly who: readonly string[];
}

export interface SpaceQuestion {
  readonly mover: Combatant;
  /** The top-left square asked about, already on the map. */
  readonly at: Square;
  readonly columns: number;
  readonly rows: number;
  readonly layers: MapLayers | null;
  readonly combatants: readonly Combatant[];
}

const keyOf = (s: Square) => `${s.col},${s.row}`;

function keys(squares: readonly Square[] | undefined): Set<string> {
  return new Set((squares ?? []).map(keyOf));
}

/** A door that is open leaves its square to stand on. */
const DOOR_OPEN = 1;

/** The squares no creature can stand on: a wall, a column, "Não dá para passar" and a shut door. */
function unstandable(layers: MapLayers | null): Set<string> {
  return keys([
    ...(layers?.walls ?? []),
    ...(layers?.threeQuarters ?? []),
    ...(layers?.noPass ?? []),
    ...(layers?.doors ?? []).filter((d) => d.state !== DOOR_OPEN),
  ]);
}

/** Whether a block one square smaller, inside the space, touches none of `out`. */
function fitsSmaller(at: Square, side: number, out: ReadonlySet<string>): boolean {
  const corners = blockSquares(at, 2);
  return corners.some((corner) => blockSquares(corner, side - 1).every((s) => !out.has(keyOf(s))));
}

/** The other creatures that stand on one of `squares`, and the squares they share with it. */
function inTheWay(q: SpaceQuestion, squares: readonly Square[]) {
  const mine = keys(squares);
  const shared = new Set<string>();
  const who: string[] = [];
  for (const o of q.combatants) {
    const pair = o.id === q.mover.mountedOnId || o.id === q.mover.riderId;
    if (o.id === q.mover.id || pair || o.defeated || !o.placed) {
      continue;
    }
    const held = heldSquares(o).filter((s) => mine.has(keyOf(s)));
    if (held.length > 0) {
      who.push(o.label);
      held.forEach((s) => shared.add(keyOf(s)));
    }
  }
  return { who, shared: squares.filter((s) => shared.has(keyOf(s))) };
}

/**
 * What the page says of the mover at a place, by the server's own rule: a wall refuses when no block one square smaller is
 * free of walls; a creature on a square that is no wall refuses; a space with a square that cannot be stood on is squeezed
 * when a block one square smaller can be. A creature of one square is never judged.
 */
export function judgeSpace(q: SpaceQuestion): SpaceJudgement {
  const side = spaceSide(q.mover);
  const block = blockSquares(q.at, side);
  const found = (
    state: SpaceState,
    blocked: readonly Square[] = [],
    who: readonly string[] = [],
    held: readonly Square[] = block,
  ): SpaceJudgement => ({ state, at: q.at, side, held, blocked, who });
  if (side === 1) {
    return found('free');
  }
  const walls = keys(q.layers?.walls);
  const walled = block.filter((s) => walls.has(keyOf(s)));
  if (walled.length > 0 && !fitsSmaller(q.at, side, walls)) {
    return found('wall', walled);
  }
  const way = inTheWay(
    q,
    block.filter((s) => !walls.has(keyOf(s))),
  );
  if (way.who.length > 0) {
    return found('taken', way.shared, way.who);
  }
  const out = unstandable(q.layers);
  const left = block.filter((s) => out.has(keyOf(s)));
  if (left.length > 0 && fitsSmaller(q.at, side, out)) {
    return found(
      'squeezed',
      left,
      [],
      block.filter((s) => !out.has(keyOf(s))),
    );
  }
  const edge =
    q.at.col === 0 || q.at.row === 0 || q.at.col + side === q.columns || q.at.row + side === q.rows;
  return found(edge ? 'edge' : 'free');
}

/** The state of the server's refusal of a master's drop for want of room; `null` for any other reason. */
export function refusedState(reason: EncounterBlockedReason): SpaceState | null {
  switch (reason) {
    case EncounterBlockedReason.WALL_ON_SQUARE:
      return 'wall';
    case EncounterBlockedReason.SQUARE_OCCUPIED:
      return 'taken';
    case EncounterBlockedReason.SPACE_OFF_MAP:
      return 'offMap';
    default:
      return null;
  }
}
