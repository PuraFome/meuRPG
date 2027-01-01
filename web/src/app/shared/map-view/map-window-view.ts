/**
 * A window on a map with fog, inside a frame of any shape. The stage is the window padded with black to the shape of the
 * frame, so nothing here reads the size of the grid but what places the drawing.
 */
import {
  computed,
  effect,
  type Signal,
  signal,
  untracked,
  type WritableSignal,
} from '@angular/core';

import type { SquareWindow, Vision } from '../../core/maps/vision';
import { boardOf } from '../combat-map/map-window';
import {
  BP_MAX,
  IDENTITY,
  MAX_SCALE,
  MIN_SCALE,
  type ViewTransform,
  clampBp,
  clampTransform,
  focusTransform,
  labelSide,
  screenToBp,
  slideToSquare,
  stepScale,
  zoomAround,
} from './map-geometry';

/** The largest square on screen, in pixels. */
const LARGEST_SQUARE = 88;
/** Basis points to one percent. */
const PERCENT = BP_MAX / 100;
/** Float noise in a scale or an offset is no difference. */
const NOISE = 1e-6;

export interface Windowed {
  readonly known: SquareWindow;
  readonly vision: Vision;
}

type Size = { readonly width: number; readonly height: number };
/** The squares the stage holds, and the frame's size in pixels. */
export type Framed = SquareWindow & Size;
type Bp = { readonly xBp: number; readonly yBp: number };
type Board = ReturnType<typeof boardOf>;

/** The window centred in the frame; a small one keeps its squares at 88 px or less. */
function frameIn(known: SquareWindow, { width, height }: Size): Framed {
  const cols = Math.max(known.cols, (known.rows * width) / height, width / LARGEST_SQUARE);
  const rows = (cols * height) / width;
  return {
    col: known.col - (cols - known.cols) / 2,
    row: known.row - (rows - known.rows) / 2,
    cols,
    rows,
    width,
    height,
  };
}

/** The smallest rectangle holding both. */
function holding(a: SquareWindow, b: SquareWindow): SquareWindow {
  const col = Math.min(a.col, b.col);
  const row = Math.min(a.row, b.row);
  const cols = Math.max(a.col + a.cols, b.col + b.cols) - col;
  return { col, row, cols, rows: Math.max(a.row + a.rows, b.row + b.rows) - row };
}

/** `t` on another frame: the same size of square, and the same square in the middle. */
function keepSquares(t: ViewTransform, from: Framed, to: Framed): ViewTransform {
  const square = (from.width * t.scale) / from.cols;
  const col = from.col + (from.width / 2 - t.x) / square;
  const row = from.row + (from.height / 2 - t.y) / square;
  return {
    scale: (square * to.cols) / to.width,
    x: to.width / 2 - (col - to.col) * square,
    y: to.height / 2 - (row - to.row) * square,
  };
}

/** A position of the grid, as one of the stage. */
function inStage(at: Bp, board: Board): Bp {
  return board
    ? {
        xBp: board.left * PERCENT + (at.xBp * board.width) / PERCENT,
        yBp: board.top * PERCENT + (at.yBp * board.height) / PERCENT,
      }
    : at;
}

/** A position of the stage, as one of the grid: past the grid it is its edge, as on the whole map. */
function offStage(at: Bp, board: Board): Bp {
  return board
    ? {
        xBp: clampBp(((at.xBp - board.left * PERCENT) * PERCENT) / board.width),
        yBp: clampBp(((at.yBp - board.top * PERCENT) * PERCENT) / board.height),
      }
    : at;
}

/** The window's side of `MapView`: what is framed, and whether the view still follows it. */
export class MapWindow {
  /** The stage the view is on. */
  private last: Framed | null = null;
  /** The person panned or zoomed: the view no longer follows what is newly seen. */
  readonly touched = signal(false);
  /** The stage: the window's own, and while the view is touched one that holds the last stage too. `null` without a window. */
  readonly framed = computed<Framed | null>(() => {
    const w = this.windowed();
    const held = this.touched() && this.last;
    return w && this.size().width > 0
      ? frameIn(held ? holding(held, w.known) : w.known, this.size())
      : null;
  });
  readonly max = computed(() => {
    const f = this.framed();
    return f ? Math.max(1, (LARGEST_SQUARE * f.cols) / f.width) : MAX_SCALE;
  });
  /** Where the grid's drawing lies in the stage; `null` where the drawing is the stage. */
  readonly board = computed(() => {
    const w = this.windowed();
    const f = this.framed();
    return w && f ? boardOf(f, w.vision.columns, w.vision.rows) : null;
  });
  readonly atMin = computed(() => this.transform().scale <= MIN_SCALE + NOISE);
  readonly atMax = computed(() => this.transform().scale >= this.max() - NOISE);
  /** Whether "Ajustar" has something to do. */
  readonly canFit = computed(() => (this.windowed() ? this.touched() : this.transform().scale > 1));

  constructor(
    private readonly windowed: Signal<Windowed | null>,
    private readonly size: Signal<Size>,
    private readonly transform: WritableSignal<ViewTransform>,
    private readonly viewport: () => HTMLElement,
  ) {
    // A window fits what was seen until the person touches the view; then every square keeps its size and place.
    effect(() => {
      const frame = this.framed();
      const max = this.max();
      untracked(() => {
        if (frame) {
          const held = this.touched() && this.last;
          const t = held ? keepSquares(transform(), held, frame) : IDENTITY;
          transform.set(clampTransform(t, frame.width, frame.height, max));
          this.last = frame;
        }
      });
    });
  }

  /** Where a screen point falls on the image. */
  bpAt(clientX: number, clientY: number): Bp {
    const rect = this.viewport().getBoundingClientRect();
    return offStage(screenToBp(clientX, clientY, rect, this.transform()), this.board());
  }

  /** Takes `next` as the view. Only what changes it is a touch. */
  set(next: ViewTransform): void {
    const t = this.transform();
    if (Math.max(...[next.scale - t.scale, next.x - t.x, next.y - t.y].map(Math.abs)) > NOISE) {
      this.touched.set(true);
      this.transform.set(next);
    }
  }

  /** The view zoomed in on a spot. */
  focus(at: Bp, scale: number): void {
    const { width, height } = this.size();
    this.set(focusTransform(inStage(at, this.board()), scale, width, height, this.max()));
  }

  /** The side of a label, from where it stands in the stage. */
  sideOf(at: Bp): string {
    const { xBp, yBp } = inStage(at, this.board());
    return labelSide(xBp, yBp);
  }

  /** `t` slid to show the square holding `at`, on the squares of the stage. */
  slide(t: ViewTransform, at: Bp, grid: { columns: number; rows: number }): ViewTransform {
    const { width, height } = this.size();
    const f = this.framed();
    const squares = f ? { columns: f.cols, rows: f.rows } : grid;
    return slideToSquare(t, inStage(at, this.board()), squares, width, height, this.max());
  }

  /** One step of the − and + buttons, around the middle. */
  step(direction: 1 | -1): void {
    const { width, height } = this.size();
    const max = this.max();
    const t = this.transform();
    const next = stepScale(t.scale, direction, max);
    this.set(zoomAround(t, next, width / 2, height / 2, width, height, max));
  }
}
