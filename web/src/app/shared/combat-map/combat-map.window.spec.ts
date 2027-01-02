import { TestBed } from '@angular/core/testing';

import type { Square } from '../../core/combat/combat-grid';
import { combatant } from '../../core/combat/combat-testing';
import { stubScreen, PHONE_HEIGHT, PHONE_WIDTH } from '../../../test-phone';
import { CombatMap } from './combat-map';

/** A 10 x 8 window that starts a square before the map's first column and row. */
const VIEW = { col: -1, row: -1, cols: 10, rows: 8 };

async function setup() {
  stubScreen(false);
  const fixture = TestBed.createComponent(CombatMap);
  const ref = fixture.componentRef;
  ref.setInput('image', { url: 'map.png', width: 480, height: 360 });
  ref.setInput('columns', 8);
  ref.setInput('rows', 6);
  ref.setInput('view', VIEW);
  ref.setInput('combatants', [combatant({ id: 'p', label: 'Pensantus', col: 2, row: 2 })]);
  ref.setInput('ownMoveId', 'p');
  ref.setInput('pickSquares', true);
  const picks: Square[] = [];
  fixture.componentInstance.choose.subscribe((s) => picks.push(s));
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const surface = el.querySelector<HTMLElement>('.cm__surface')!;
  const tap = (col: number, row: number) =>
    surface.dispatchEvent(
      new MouseEvent('click', {
        bubbles: true,
        clientX: ((col - VIEW.col + 0.5) / VIEW.cols) * PHONE_WIDTH,
        clientY: ((row - VIEW.row + 0.5) / VIEW.rows) * PHONE_HEIGHT,
      }),
    );
  return { fixture, el, ref, picks, surface, tap };
}

describe('CombatMap with a window', () => {
  it('draws the grid inside the window, where the window puts it', async () => {
    const t = await setup();
    const board = t.el.querySelector<HTMLElement>('.cm__board')!;
    expect(parseFloat(board.style.left)).toBe(10);
    expect(parseFloat(board.style.top)).toBe(12.5);
    expect(parseFloat(board.style.width)).toBe(80);
    expect(parseFloat(board.style.height)).toBe(75);
    expect(board.style.getPropertyValue('--cols')).toBe('8');
  });

  it('answers a tap past the edge with the square under it', async () => {
    const t = await setup();
    t.tap(-1, -1);
    t.tap(8, 6);
    expect(t.picks).toEqual([
      { col: -1, row: -1 },
      { col: 8, row: 6 },
    ]);
  });

  it('moves the arrows to the sides of the window, past the edge of the map', async () => {
    const t = await setup();
    t.ref.setInput('chosen', { square: { col: 0, row: 5 }, refused: false });
    await t.fixture.whenStable();
    for (const key of ['ArrowLeft', 'ArrowDown']) {
      t.surface.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }));
    }
    expect(t.picks).toEqual([
      { col: -1, row: 5 },
      { col: 0, row: 6 },
    ]);
  });
});
