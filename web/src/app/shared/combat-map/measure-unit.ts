import { type Signal, effect, signal } from '@angular/core';

import type { SquareWindow } from '../../core/maps/vision';

/**
 * The width of one square of the map in px, followed with a `ResizeObserver` (0 until the map is drawn, and where there is none):
 * the labels of the target choice are laid out in px. Call it in a field initialiser (it needs an injection context).
 */
export function watchUnit(
  surface: () => HTMLElement | undefined,
  columns: () => number,
): Signal<number> {
  const unit = signal(0);
  effect((onCleanup) => {
    const el = surface();
    const cols = columns();
    if (!el || cols <= 0 || typeof ResizeObserver === 'undefined') {
      return;
    }
    const read = () => unit.set(el.getBoundingClientRect().width / cols);
    read();
    const observer = new ResizeObserver(read);
    observer.observe(el);
    onCleanup(() => observer.disconnect());
  });
  return unit.asReadonly();
}

/** The path of the grid's lines over the frame, in the grid's squares (a 1 px SVG over the map). */
export function gridPath({ col, row, cols, rows }: SquareWindow): string {
  const parts: string[] = [];
  for (let c = col; c <= col + cols; c++) {
    parts.push(`M${c} ${row}V${row + rows}`);
  }
  for (let r = row; r <= row + rows; r++) {
    parts.push(`M${col} ${r}H${col + cols}`);
  }
  return parts.join('');
}
