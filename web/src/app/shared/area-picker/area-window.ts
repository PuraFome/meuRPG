import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterRenderEffect,
  computed,
  input,
  signal,
  untracked,
  viewChild,
} from '@angular/core';

import type { AreaPick } from '../../core/combat/area-flow';
import type { Square } from '../../core/combat/combat-grid';
import type { SquareWindow } from '../../core/maps/vision';
import { watchUnit } from '../combat-map/measure-unit';
import { PHONE_QUERY, mediaQuery } from '../map-view/media-query';
import { BIG_MAP_COLUMNS, PHONE_CELLS, ZOOM_CELLS } from './area-moves';
import { AreaZoom } from './area-zoom';

/** Half a square: from its corner to its middle. */
const HALF = 0.5;

/**
 * The window a place is picked through: the map (projected, drawn with `cell()` as its square's side), its legend
 * (`[legend]`) and the zoom.
 *
 * - **Phone:** squares of 44 px at the start, then 30, 22 and the whole map; a step that would be smaller than the whole map
 *   is left out. The zoom is under the map, at the right of the legend. The first view and each step centre `focus`. One
 *   finger pans by the browser's own scrolling.
 * - **Wider:** the whole map, with the zoom over its corner when it has more than `BIG_MAP_COLUMNS` columns.
 *
 * A tap never moves the window: only a step of the zoom, `show` and `keep` do.
 */
@Component({
  selector: 'app-area-window',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AreaZoom],
  template: `
    <div class="zoomable">
      <div #scroller class="scroller" [class.scroller--zoomed]="cell() !== null" [class.scroller--phone]="phone()">
        <ng-content />
      </div>
      @if (!phone() && last() > 0) {
        <app-area-zoom [zoom]="step()" [last]="last()" (zoomChange)="chosen.set(steps()[$event])" />
      }
    </div>
    <div class="below">
      <div class="below__legend"><ng-content select="[legend]" /></div>
      @if (phone() && last() > 0) {
        <app-area-zoom [below]="true" [zoom]="step()" [last]="last()" (zoomChange)="chosen.set(steps()[$event])" />
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-3);
      min-width: 0;
    }

    // A zoomed map is wider than the screen, so this box scrolls; on a phone it is a window, not the whole page.
    .zoomable {
      position: relative;
    }

    .scroller--zoomed {
      overflow: auto;
      overscroll-behavior: contain;
      max-height: 320px;
    }

    .scroller--phone {
      scrollbar-width: none;
    }

    .below {
      display: flex;
      align-items: flex-start;
      gap: var(--mr-space-2);
    }

    .below:has(> .below__legend:empty:only-child) {
      display: none;
    }

    .below__legend {
      flex: 1;
      min-width: 0;
    }
  `,
})
export class AreaWindow {
  readonly columns = input.required<number>();
  /** The squares the map shows when it is a window and not the grid (the same `view` as the map's). */
  readonly view = input<SquareWindow | null>(null);
  private readonly cols = computed(() => this.view()?.cols ?? this.columns());
  /** The square kept in the middle when the view opens or a step changes: the chosen point, else the caster. */
  readonly focus = input<Square | null>(null);
  /** The map only shows: the whole of it, and no zoom. */
  readonly off = input(false);

  readonly phone = mediaQuery(PHONE_QUERY);
  private readonly coarse = mediaQuery('(pointer: coarse)');
  /** A finger is what picks: on a phone, and on a wider screen with a coarse pointer. */
  readonly touch = computed(() => this.phone() || this.coarse());
  private readonly scroller = viewChild.required<ElementRef<HTMLElement>>('scroller');
  /** The side of a square of the whole map in this box, in px (0 until it is measured). */
  private readonly fit = watchUnit(
    () => this.scroller().nativeElement,
    () => this.cols(),
  );
  /** The sides of a square, step by step: the whole map first (`null`), the closest last. */
  protected readonly steps = computed<readonly (number | null)[]>(() => {
    if (this.off()) {
      return [null];
    }
    if (this.phone()) {
      return [null, ...PHONE_CELLS.filter((px) => px > this.fit())];
    }
    return this.cols() > BIG_MAP_COLUMNS ? ZOOM_CELLS : [null];
  });
  /** 0 with no zoom: the map is whole and there is nothing to pan. */
  readonly last = computed(() => this.steps().length - 1);
  /** The side chosen, kept when the steps change; until then a phone is at the closest, a wider screen at the whole map. */
  protected readonly chosen = signal<number | null | undefined>(undefined);
  protected readonly step = computed(() => {
    const side = this.chosen();
    if (side === undefined) {
      return this.phone() ? this.last() : 0;
    }
    return Math.max(0, this.steps().indexOf(side));
  });
  readonly cell = computed(() => this.steps()[this.step()] ?? null);
  /** The squares are too small to be sure of a tap. */
  readonly small = computed(
    () => !this.phone() || (this.cell() ?? this.fit()) < PHONE_CELLS[PHONE_CELLS.length - 1],
  );

  constructor() {
    afterRenderEffect(() => {
      if (this.cell() !== null && this.phone()) {
        untracked(() => this.show(this.focus()));
      }
    });
    // A window that starts sooner than before is scrolled by as much: each square stays where it was on screen.
    let was = { col: 0, row: 0, cell: null as number | null };
    afterRenderEffect(() => {
      const { col, row } = this.view() ?? { col: 0, row: 0 };
      const cell = this.cell();
      if (cell !== null && was.cell === cell) {
        const box = this.scroller().nativeElement;
        box.scrollLeft += (was.col - col) * cell;
        box.scrollTop += (was.row - row) * cell;
      }
      was = { col, row, cell };
    });
  }

  /** Brings a picked square that left a phone's window back into it. */
  keep(pick: AreaPick): void {
    if (pick.kind !== 'point') {
      return;
    }
    const { square } = pick;
    const box = this.scroller().nativeElement;
    const px = this.cell();
    const out = (at: number, from: number, size: number) =>
      at * px! < from || (at + 1) * px! > from + size;
    if (
      this.phone() &&
      px !== null &&
      (out(square.col - (this.view()?.col ?? 0), box.scrollLeft, box.clientWidth) ||
        out(square.row - (this.view()?.row ?? 0), box.scrollTop, box.clientHeight))
    ) {
      this.show(square);
    }
  }

  /** Scrolls the window, never the page, to have the square in its middle. */
  show(square: Square | null): void {
    const box = this.scroller().nativeElement;
    const px = this.cell();
    if (square && px !== null) {
      box.scrollLeft = (square.col - (this.view()?.col ?? 0) + HALF) * px - box.clientWidth / 2;
      box.scrollTop = (square.row - (this.view()?.row ?? 0) + HALF) * px - box.clientHeight / 2;
    }
  }
}
