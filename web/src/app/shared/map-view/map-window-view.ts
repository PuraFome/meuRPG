/**
 * The arithmetic of a window on a map with fog, inside a frame of any shape. The stage is the window padded with black to
 * the shape of the frame, so nothing here reads the size of the grid but `boardShare`, which places the drawing.
 */
import { arrowStep } from '../../core/combat/combat-grid';
import { knownAt, type SquareWindow, type Vision } from '../../core/maps/vision';
import { boardOf } from '../combat-map/map-window';
import { BP_MAX, type Limits, type ViewTransform, clamp } from './map-geometry';

/** The largest square on screen, in pixels. */
const LARGEST_SQUARE = 88;
/** How many squares Shift and an arrow go. */
const SHIFT_SQUARES = 5;

export interface Windowed {
  readonly known: SquareWindow;
  readonly vision: Vision;
}

/** The squares the stage holds, and the frame's size in pixels. */
export interface Framed {
  readonly col: number;
  readonly row: number;
  readonly squares: { readonly columns: number; readonly rows: number };
  readonly width: number;
  readonly height: number;
}

interface Bp {
  readonly xBp: number;
  readonly yBp: number;
}

type Board = ReturnType<typeof boardOf>;

/** The window centred in the frame; a small one keeps its squares at 88 px or less. */
export function frameIn(known: SquareWindow, size: { width: number; height: number }): Framed {
  const { width, height } = size;
  const columns = Math.max(known.cols, (known.rows * width) / height, width / LARGEST_SQUARE);
  const rows = (columns * height) / width;
  return {
    col: known.col - Math.floor((columns - known.cols) / 2),
    row: known.row - Math.floor((rows - known.rows) / 2),
    squares: { columns, rows },
    width,
    height,
  };
}

/** The pan stops at the window, and the zoom at the largest square. */
export function limitsOf(known: SquareWindow, f: Framed): Limits {
  const { columns, rows } = f.squares;
  return {
    max: Math.max(1, (LARGEST_SQUARE * columns) / f.width),
    left: (known.col - f.col) / columns,
    right: (known.col + known.cols - f.col) / columns,
    top: (known.row - f.row) / rows,
    bottom: (known.row + known.rows - f.row) / rows,
  };
}

/** `t` on another frame: the same size of square, and the same square in the middle. */
export function keepSquares(t: ViewTransform, from: Framed, to: Framed): ViewTransform {
  const square = (from.width * t.scale) / from.squares.columns;
  const col = from.col + (from.width / 2 - t.x) / square;
  const row = from.row + (from.height / 2 - t.y) / square;
  return {
    scale: (square * to.squares.columns) / to.width,
    x: to.width / 2 - (col - to.col) * square,
    y: to.height / 2 - (row - to.row) * square,
  };
}

export function boardShare(w: Windowed | null, f: Framed | null): Board {
  return w && f
    ? boardOf(
        { ...f, cols: f.squares.columns, rows: f.squares.rows },
        w.vision.columns,
        w.vision.rows,
      )
    : null;
}

/** A position of the grid, as one of the stage. */
export function inStage(at: Bp, board: Board): Bp {
  return board
    ? {
        xBp: board.left * 100 + (at.xBp * board.width) / 100,
        yBp: board.top * 100 + (at.yBp * board.height) / 100,
      }
    : at;
}

/** A position of the stage, as one of the grid: past the grid it is under 0 or over 10000. */
export function offStage(at: Bp, board: Board): Bp {
  return board
    ? {
        xBp: ((at.xBp - board.left * 100) * 100) / board.width,
        yBp: ((at.yBp - board.top * 100) * 100) / board.height,
      }
    : at;
}

function squareOf({ vision }: Windowed, at: Bp) {
  return {
    col: Math.floor((at.xBp / BP_MAX) * vision.columns),
    row: Math.floor((at.yBp / BP_MAX) * vision.rows),
  };
}

/** Whether a drop or a tap may be told: always without a window, and in one only on a square seen. */
export function seenAt(w: Windowed | null, at: Bp): boolean {
  return !w || knownAt(w.vision, squareOf(w, at));
}

/** An arrow key in a window moves by a square (Shift: five), kept inside the window. */
export function squareNudge(key: string, shift: boolean, from: Bp, w: Windowed): Bp | null {
  const way = arrowStep(key);
  if (!way) {
    return null;
  }
  const times = shift ? SHIFT_SQUARES : 1;
  const at = squareOf(w, from);
  const { known, vision } = w;
  const col = clamp(at.col + way.dc * times, known.col, known.col + known.cols - 1);
  const row = clamp(at.row + way.dr * times, known.row, known.row + known.rows - 1);
  return {
    xBp: Math.round(((col + 0.5) / vision.columns) * BP_MAX),
    yBp: Math.round(((row + 0.5) / vision.rows) * BP_MAX),
  };
}
