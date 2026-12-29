/**
 * Why the cast sheet's attack roll is off. While the turn's options are read again after a change, no attack roll is
 * offered and the sheet says why. Once the cast is sent, made or has nothing left to roll, the sheet follows no read.
 */

import { computed } from '@angular/core';

import type { CastChoices } from './cast-choices';
import type { CastDuplicates } from './cast-duplicates';
import type { CastSheetData } from './cast-sheet-types';
import type { CastState } from './cast-state';

export class CastReading {
  readonly reading = computed(() => {
    const open = this.ch.kind() === 'attack' && !this.s.sent() && !this.s.done() && !this.stopped();
    return (open && this.data.reading?.()) || '';
  });
  /** The buttons of the one d20 field, and of the pair. */
  readonly blocked = computed(() => this.ch.refused() || !!this.reading());
  readonly describedBy = computed(() =>
    [this.dups.noteIds(), this.ch.beyondLineId(), this.reading() ? 'cast-reading' : '']
      .filter(Boolean)
      .join(' '),
  );
  /** The id of the line that turns the typed rays off, while it is said. */
  readonly offBy = computed(() => (this.reading() ? 'cast-reading' : ''));
  readonly raysNotReady = computed(() => !this.ch.ready() || !!this.reading());

  constructor(
    private readonly data: CastSheetData,
    private readonly ch: CastChoices,
    private readonly dups: CastDuplicates,
    private readonly s: CastState,
    /** The window went away, or the cast waits for an answer: nothing is left to roll. */
    private readonly stopped: () => boolean,
  ) {}
}
