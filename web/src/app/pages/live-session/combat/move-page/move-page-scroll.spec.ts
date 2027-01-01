import { type ElementRef, signal } from '@angular/core';

import { MapScroll } from './move-page-scroll';

const CELL = 30;

/** A scroller 354 px wide over a window whose grid drawing starts `off` squares into it. */
function scrolled(col: number, off: number): number[] {
  const el = {
    scrollLeft: 0,
    scrollTop: 0,
    clientWidth: 354,
    clientHeight: 320,
    querySelector: () => ({ offsetLeft: off * CELL, offsetTop: off * CELL }),
  };
  const scroller = signal({ nativeElement: el } as unknown as ElementRef<HTMLElement>);
  new MapScroll(scroller, signal(CELL), signal(false), signal(1)).centreOn({ col, row: col });
  return [el.scrollLeft, el.scrollTop];
}

describe('MapScroll.centreOn in a window', () => {
  it('opens at the same scroll for the same part seen at the side of the grid and away from it', () => {
    // The token is two squares into the window in both: column 0 of the grid, and column 5.
    expect(scrolled(0, 2)).toEqual(scrolled(5, -3));
    expect(scrolled(0, 2)).toEqual([0, 0]);
    expect(scrolled(9, 2)).toEqual(scrolled(14, -3));
  });
});
