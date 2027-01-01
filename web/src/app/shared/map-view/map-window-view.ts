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
  type ViewTransform,
  clampBp,
  clampTransform,
  focusTransform,
  screenToBp,
  slideToSquare,
  stepScale,
  zoomAround,
} from './map-geometry';

/** The largest square on screen, in pixels. */
const LARGEST_SQUARE = 88;
/** Basis points to one percent. */
const PERCENT = BP_MAX / 100;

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
  /** The person panned or zoomed: the view no longer follows what is newly seen. */
  readonly touched = signal(false);
  /** `null` without a window. */
  readonly framed = computed<Framed | null>(() => {
    const w = this.windowed();
    return w && this.size().width > 0 ? frameIn(w.known, this.size()) : null;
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
  readonly atMax = computed(() => this.transform().scale >= this.max());
  /** Whether "Ajustar" has something to do. */
  readonly canFit = computed(() => (this.windowed() ? this.touched() : this.transform().scale > 1));

  constructor(
    private readonly windowed: Signal<Windowed | null>,
    private readonly size: Signal<Size>,
    private readonly transform: WritableSignal<ViewTransform>,
    private readonly viewport: () => HTMLElement,
  ) {
    // A window fits what was seen until the person touches the view; then every square keeps its place.
    let last: Framed | null = null;
    effect(() => {
      const frame = this.framed();
      const max = this.max();
      untracked(() => {
        if (frame) {
          const t = this.touched() && last ? keepSquares(transform(), last, frame) : IDENTITY;
          transform.set(clampTransform(t, frame.width, frame.height, max));
          last = frame;
        }
      });
    });
  }

  /** Where a screen point falls on the image. */
  bpAt(clientX: number, clientY: number): Bp {
    const rect = this.viewport().getBoundingClientRect();
    return offStage(screenToBp(clientX, clientY, rect, this.transform()), this.board());
  }

  /** The view zoomed in on a spot, which is then no longer followed. */
  focus(at: Bp, scale: number): ViewTransform {
    const { width, height } = this.size();
    this.touched.set(true);
    return focusTransform(inStage(at, this.board()), scale, width, height, this.max());
  }

  /** `t` slid to show the square holding `at`, on the squares of the stage. */
  slide(t: ViewTransform, at: Bp, grid: { columns: number; rows: number }): ViewTransform {
    const { width, height } = this.size();
    const f = this.framed();
    const squares = f ? { columns: f.cols, rows: f.rows } : grid;
    return slideToSquare(t, inStage(at, this.board()), squares, width, height, this.max());
  }

  /** One step of the − and + buttons, around the middle. */
  step(t: ViewTransform, direction: 1 | -1): ViewTransform {
    const { width, height } = this.size();
    const max = this.max();
    this.touched.set(true);
    const next = stepScale(t.scale, direction, max);
    return zoomAround(t, next, width / 2, height / 2, width, height, max);
  }
}
