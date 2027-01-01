import type { Combatant } from '../../../gen/meurpg/play/v1/combat_pb';
import { type Square, squareAt } from '../../core/combat/combat-grid';
import { conditionTags } from '../../core/combat/conditions';
import { squareCount, type SquareWindow } from '../../core/maps/vision';

/** The squares a map's frame shows: its window, else the grid. */
export function frameOf(view: SquareWindow | null, columns: number, rows: number): SquareWindow {
  return view ?? { col: 0, row: 0, cols: columns, rows };
}

/** A token in the list for a screen reader: its name, its square and its conditions. */
export function listedText(c: Combatant, view: SquareWindow | null): string {
  const { col, row } = squareCount(c, view);
  const squeezed = c.squeezed ? ['Espremido'] : [];
  return [`${c.label}, coluna ${col}, linha ${row}`, ...conditionTags(c), ...squeezed].join(', ');
}

/** The square of the frame under a pointer over `surface`. */
export function squareIn(frame: SquareWindow, surface: HTMLElement, event: MouseEvent): Square {
  const rect = surface.getBoundingClientRect();
  const x = (event.clientX - rect.left) / Math.max(rect.width, 1);
  const y = (event.clientY - rect.top) / Math.max(rect.height, 1);
  const at = squareAt(x, y, frame.cols, frame.rows);
  return { col: at.col + frame.col, row: at.row + frame.row };
}

/** The square kept inside the frame. */
export function keptIn(frame: SquareWindow, s: Square): Square {
  return {
    col: Math.min(frame.col + frame.cols - 1, Math.max(frame.col, s.col)),
    row: Math.min(frame.row + frame.rows - 1, Math.max(frame.row, s.row)),
  };
}

/** Where the grid's drawing lies in a window, in percent of it; and in `past`, how far the window goes past that drawing,
 * for a layer that takes the taps. `null` without a window. */
export function boardOf(view: SquareWindow | null, columns: number, rows: number) {
  if (!view) {
    return null;
  }
  const past = [
    view.row / rows,
    (columns - view.col - view.cols) / columns,
    (rows - view.row - view.rows) / rows,
    view.col / columns,
  ];
  return {
    left: (-view.col / view.cols) * 100,
    top: (-view.row / view.rows) * 100,
    width: (columns / view.cols) * 100,
    height: (rows / view.rows) * 100,
    past: past.map((share) => `${share * 100}%`).join(' '),
  };
}
