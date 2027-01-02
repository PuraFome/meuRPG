import { type ElementRef, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';

import type { Square } from '../../../../core/combat/combat-grid';
import { MapScroll } from './move-page-scroll';

describe('MapScroll, the chosen square comes into view', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    document.body.replaceChildren();
  });

  /** A square under the dock, in a frame that stands in `.full-fight` or in the page. */
  function choose(full: boolean, from: Square = { col: 0, row: 0 }) {
    const host = document.body.appendChild(document.createElement('div'));
    host.className = full ? 'full-fight' : '';
    host.scrollBy = vi.fn();
    const frame = host.appendChild(document.createElement('div'));
    const dock = document.createElement('div');
    dock.getBoundingClientRect = () => ({ top: 300 }) as DOMRect;
    const page = vi.spyOn(window, 'scrollBy').mockImplementation(() => undefined);
    const chosen = signal<Square | null>(null);
    TestBed.runInInjectionContext(() =>
      new MapScroll(
        signal<ElementRef<HTMLElement>>({ nativeElement: frame }),
        signal(44),
        signal(false),
        signal(1),
        signal(from),
        signal(null),
      ).follow(chosen, signal<ElementRef<HTMLElement>>({ nativeElement: dock })),
    );
    chosen.set({ col: from.col, row: from.row + 8 });
    TestBed.tick();
    return { page, host: host.scrollBy };
  }

  it('scrolls the fight that fills the screen, not the window', () => {
    const { page, host } = choose(true);
    expect(host).toHaveBeenCalledTimes(1);
    expect(page).not.toHaveBeenCalled();
  });

  it('counts the square from the first square of the window', () => {
    const { page } = choose(false);
    const grid = page.mock.calls[0];
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
    expect(choose(false, { col: -2, row: -2 }).page.mock.calls[0]).toEqual(grid);
  });

  it('scrolls the page outside full screen', () => {
    const { page, host } = choose(false);
    expect(page).toHaveBeenCalledTimes(1);
    expect(host).not.toHaveBeenCalled();
  });
});
