import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { HitNews, type Hurt } from './hit-news';
import type { OwnHit } from './own-hit';

describe('HitNews', () => {
  const visible = signal(true);
  const ownHit = signal<OwnHit | null>(null);
  const correction = signal(0);
  const shown = signal<Hurt | null>(null);
  const tick = (ms: number) => {
    vi.advanceTimersByTime(ms);
    TestBed.tick();
  };
  beforeEach(() => {
    vi.useFakeTimers();
    visible.set(true);
    ownHit.set(null);
    correction.set(0);
    shown.set(null);
    TestBed.runInInjectionContext(() => new HitNews(visible, ownHit, correction, shown));
    TestBed.tick();
  });
  afterEach(() => vi.useRealTimers());

  it('shows a hit for 8 s of visible page', () => {
    ownHit.set({ id: '1', text: 'a.' });
    tick(0);
    tick(5000);
    visible.set(false);
    tick(0);
    tick(60000);
    expect(shown()).toEqual({ id: '1', text: 'a.' });
    visible.set(true);
    tick(0);
    tick(2999);
    expect(shown()).not.toBeNull();
    tick(1);
    expect(shown()).toBeNull();
  });

  it('starts the time again for a second hit, and says the master\u2019s correction', () => {
    ownHit.set({ id: '1', text: 'a.' });
    tick(0);
    tick(6000);
    ownHit.set({ id: '2', text: 'b.' });
    tick(0);
    tick(7000);
    expect(shown()).toMatchObject({ id: '2' });
    correction.set(9);
    tick(0);
    expect(shown()).toBe('correction');
    tick(8000);
    expect(shown()).toBeNull();
    // The same correction told again moves nothing.
    correction.set(9);
    tick(0);
    expect(shown()).toBeNull();
  });
});
