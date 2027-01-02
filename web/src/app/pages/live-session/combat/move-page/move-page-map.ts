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
import { frameOf } from '../../../../shared/combat-map/map-window';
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

/** The map of "Mover": its window (a player's on a map with fog, else the grid), which everything counts from, the size of a
 * square, the zoom and the scroll. Call it in the page's field initializers (it needs an injection context). */
export class MovePageMap {
  readonly view: Signal<SquareWindow | null>;
  readonly frame: Signal<SquareWindow>;
  /** The side of a square; `null` fits the map to its column. */
  readonly cellPx: Signal<number | null>;
  readonly atMin: Signal<boolean>;
  readonly atMax: Signal<boolean>;
  private readonly room = signal<{ width: number; height: number } | null>(null);
  /** The side of a square that was chosen; `null` shows the whole window. */
  private readonly size = signal<number | null>(null);
  private readonly shown: Signal<number>;
  private readonly whole: Signal<number>;
  readonly scroll: MapScroll;
  /** The first enlargement brings the choice (or the token) to the middle. */
  private centreNext = false;

  constructor(i: MovePageMapInputs) {
    this.view = computed(() => fightWindow(i.fog(), i.encounter().combatants, i.isMaster()));
    this.frame = computed(() =>
      frameOf(this.view(), i.encounter().gridColumns, i.encounter().gridRows),
    );
    // Down to a half pixel, so no column or row is left out.
    this.whole = computed(() => {
      const room = this.room();
      const { cols, rows } = this.frame();
      return room?.width && room.height
        ? Math.floor(Math.min(room.width / cols, room.height / rows) * 2) / 2
        : CELL_PX;
    });
    this.shown = computed(() => Math.max(this.size() ?? 0, this.whole()));
    const cell = computed(() => (i.readOnly() ? CELL_PX : this.shown()));
    this.cellPx = computed(() => (i.wide() ? null : cell()));
    this.atMin = computed(() => this.shown() <= this.whole());
    this.atMax = computed(() => this.shown() >= ZOOM_PX.closest);
    this.scroll = new MapScroll(i.scroller, cell, i.wide, i.side, this.frame, this.room);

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
      this.size();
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

  /** "+" goes to the next size larger than the one shown, "−" to the next smaller one or to the whole window. */
  zoomBy(delta: 1 | -1): void {
    const now = this.shown();
    const steps: readonly number[] = Object.values(ZOOM_PX);
    const next =
      delta > 0
        ? (steps.find((px) => px > now) ?? this.size())
        : (steps.filter((px) => px < now && px > this.whole()).pop() ??
          (this.atMin() ? this.size() : null));
    this.centreNext = delta > 0 && this.atMin() && next !== null;
    this.size.set(next);
  }

  /** The square one arrow key away, inside the window. */
  step(from: Square, key: string): Square {
    const { col, row, cols, rows } = this.frame();
    const to = stepSquare({ col: from.col - col, row: from.row - row }, key, cols, rows);
    return { col: to.col + col, row: to.row + row };
  }
}
