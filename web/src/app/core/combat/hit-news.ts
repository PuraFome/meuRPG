import { type Signal, type WritableSignal, effect, signal, untracked } from '@angular/core';

import { TOAST_MS } from '../traps/toast-queue';
import type { OwnHit } from './own-hit';

/** What changed the character's hit points a moment ago: a damage that landed, or the master's correction. */
export type Hurt = OwnHit | 'correction';

/**
 * What else says a change of the hit points, so the vitals do not say it again: `card`, the character's own numbers on
 * the turn card or under a creature's card (they say all of it); `bar`, the turn bar, and `strip`, which say a hit and no cure; `false`, nothing.
 */
export type SaidElsewhere = false | 'card' | 'bar' | 'strip';

/**
 * Keeps the latest hit in `shown` for `TOAST_MS` of a visible page: a hidden one stops the count, so a locked phone
 * still finds it. A new one starts the time again. Call it in an injection context.
 */
export class HitNews {
  private left = 0;

  constructor(
    visible: Signal<boolean>,
    ownHit: Signal<OwnHit | null>,
    correction: Signal<number>,
    shown: WritableSignal<Hurt | null>,
  ) {
    const show = (hurt: Hurt) => {
      this.left = TOAST_MS;
      shown.set(hurt);
      this.version.update((n) => n + 1);
    };
    effect(() => {
      const hit = ownHit();
      if (hit) {
        untracked(() => show(hit));
      }
    });
    effect(() => {
      if (correction()) {
        untracked(() => show('correction'));
      }
    });
    effect((onCleanup) => {
      this.version();
      if (untracked(shown) === null || !visible()) {
        return;
      }
      const from = Date.now();
      const started = this.version();
      const timer = setTimeout(() => shown.set(null), this.left);
      onCleanup(() => {
        clearTimeout(timer);
        // A newer hit has its own whole time.
        if (started === untracked(this.version)) {
          this.left -= Date.now() - from;
        }
      });
    });
  }

  private readonly version = signal(0);
}
