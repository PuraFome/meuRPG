/**
 * Why the cast sheet's attack roll is off. While the turn's options are read again after a change, no attack roll is
 * offered and the sheet says why.
 */

import { computed } from '@angular/core';

import type { CastChoices } from './cast-choices';
import type { CastDuplicates } from './cast-duplicates';
import type { CastRayView } from './cast-ray-view';
import type { CastSheetData } from './cast-sheet-types';

export class CastReading {
  readonly reading = computed(() => this.ch.kind() === 'attack' && !!this.data.reading?.());
  /** The buttons of the one d20 field, and of the pair. */
  readonly blocked = computed(() => this.ch.refused() || this.reading());
  readonly describedBy = computed(() =>
    [this.dups.noteIds(), this.ch.beyondLineId(), this.reading() ? 'cast-reading' : '']
      .filter(Boolean)
      .join(' '),
  );
  /** The rays' buttons. */
  readonly rays = computed(() => (this.reading() ? 'Lendo as suas opções…' : this.rv.blocked()));
  readonly raysNotReady = computed(() => !this.ch.ready() || this.reading());

  constructor(
    private readonly data: CastSheetData,
    private readonly ch: CastChoices,
    private readonly rv: CastRayView,
    private readonly dups: CastDuplicates,
  ) {}
}
