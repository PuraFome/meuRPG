import {
  type ElementRef,
  type Signal,
  afterNextRender,
  afterRenderEffect,
  computed,
  effect,
  signal,
  untracked,
} from '@angular/core';

import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type Square, stepSquare } from '../../../../core/combat/combat-grid';
import { type SquareWindow, type Vision, fightWindow } from '../../../../core/maps/vision';
import { MapScroll } from './move-page-scroll';

/** The sides of a square the zoom goes through above the whole map, in pixels. */
const ZOOM_PX = { near: 30, closer: 40, closest: 52 } as const;
/** "Ver mapa", and the map before its room is measured. */
const CELL_PX = ZOOM_PX.near;

export interface MovePageMapInputs {
  readonly scroller: Signal<ElementRef<HTMLElement> | undefined>;
  readonly encounter: Signal<Encounter>;
  readonly fog: Signal<Vision | null>;
  readonly isMaster: Signal<boolean>;
  readonly readOnly: Signal<boolean>;
  /** Below 1024 px the map has the zoom; above it, it fits its column. */
  readonly wide: Signal<boolean>;
  readonly origin: Signal<Square>;
  readonly chosen: Signal<Square | null>;
  /** The side of the mover's space, in squares. */
  readonly side: Signal<number>;
}

/**
 * The map of the "Mover" page: the window it counts from, the size of a square, the zoom and the
 * scroll. Everything counts from the window: a player's on a map with fog, the grid otherwise.
 * Call it in the page's field initializers (it needs an injection context).
 */
export class MovePageMap {
  readonly view: Signal<SquareWindow | null>;
  readonly frame: Signal<SquareWindow>;
  /** The side of a square; `null` fits the map to its column. */
  readonly cellPx: Signal<number | null>;
  readonly atMin: Signal<boolean>;
  readonly atMax: Signal<boolean>;
  private readonly room = signal<{ width: number; height: number } | null>(null);
  /** `0` is the whole window. */
  private readonly zoom = signal(0);
  private readonly sizes: Signal<readonly number[]>;
  private readonly scroll: MapScroll;
  /** The first enlargement brings the choice (or the token) to the middle. */
  private centreNext = false;

  constructor(i: MovePageMapInputs) {
    this.view = computed(() => fightWindow(i.fog(), i.encounter().combatants, i.isMaster()));
    this.frame = computed(() => {
      const { gridColumns, gridRows } = i.encounter();
      return this.view() ?? { col: 0, row: 0, cols: gridColumns, rows: gridRows };
    });
    // Down to a half pixel, so no column or row is left out.
    const whole = computed(() => {
      const room = this.room();
      const { cols, rows } = this.frame();
      return room?.width && room.height
        ? Math.floor(Math.min(room.width / cols, room.height / rows) * 2) / 2
        : CELL_PX;
    });
    this.sizes = computed(() => [whole(), ...Object.values(ZOOM_PX).filter((px) => px > whole())]);
    const step = computed(() => Math.min(this.zoom(), this.sizes().length - 1));
    const cell = computed(() => (i.readOnly() ? CELL_PX : this.sizes()[step()]));
    this.cellPx = computed(() => (i.wide() ? null : cell()));
    this.atMin = computed(() => step() === 0);
    this.atMax = computed(() => step() === this.sizes().length - 1);
    this.scroll = new MapScroll(i.scroller, cell, i.wide, i.side, this.frame);

    effect((onCleanup) => {
      const el = i.scroller()?.nativeElement;
      if (!el || typeof ResizeObserver === 'undefined') {
        return;
      }
      // The border box: a scroll bar of the zoomed map does not change the room.
      const observer = new ResizeObserver(() =>
        this.room.set({ width: el.offsetWidth, height: el.offsetHeight }),
      );
      observer.observe(el);
      onCleanup(() => observer.disconnect());
    });
    afterRenderEffect(() => {
      this.zoom();
      if (this.centreNext) {
        this.centreNext = false;
        untracked(() => this.scroll.centreOn(i.chosen() ?? i.origin()));
      }
    });
    // "Ver mapa" has no whole size: it opens on the token.
    afterNextRender(() => {
      if (i.readOnly()) {
        this.scroll.centreOn(i.origin());
      }
    });
  }

  zoomBy(delta: 1 | -1): void {
    const last = this.sizes().length - 1;
    this.centreNext = this.zoom() === 0 && delta > 0 && last > 0;
    this.zoom.update((z) => Math.min(last, Math.max(0, z + delta)));
  }

  /** The square one arrow key away, inside the window. */
  step(from: Square, key: string): Square {
    const { col, row, cols, rows } = this.frame();
    const to = stepSquare({ col: from.col - col, row: from.row - row }, key, cols, rows);
    return { col: to.col + col, row: to.row + row };
  }

  follow(chosen: Signal<Square | null>, dock: Signal<ElementRef<HTMLElement> | undefined>): void {
    this.scroll.follow(chosen, dock);
  }
}
