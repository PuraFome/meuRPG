// Without a map: how far the creatures a readied action goes to are, and whether the answer can reach them.
import { type Signal, computed, signal } from '@angular/core';

import type { ReactionAnswer } from '../../../../core/combat/combat-client-types';
import { type DistanceRow, distanceLineId } from '../../../../core/combat/reach-mark';
import {
  type ReleasePick,
  type ReleasePlan,
  aimedRows,
  aimedUse,
} from '../../../../core/combat/readied-release';

export class ReadiedReach {
  /** How far each creature of the list is, as the list shows it. */
  readonly distances = signal<ReadonlyMap<string, DistanceRow>>(new Map());
  private readonly aimed = computed(() =>
    aimedRows(this.plan(), this.release(), this.target(), this.distances()),
  );
  /** A player's choice does not reach: the use is off, described by its line. */
  readonly unreached = computed(() => this.aimed().find(([, r]) => r.refused)?.[0]);
  readonly line = computed(() => {
    const id = this.unreached() ?? this.aimed().find(([, r]) => r.mark)?.[0];
    return id ? distanceLineId(id, this.data.readied?.id) : null;
  });

  constructor(
    private readonly plan: Signal<ReleasePlan | null>,
    private readonly release: Signal<ReleasePick>,
    private readonly target: Signal<string | null>,
    private readonly data: { readonly readied?: { readonly id: string } },
  ) {}

  /** The answer that uses the readied action on what is picked, with its distances. */
  use(): ReactionAnswer | null {
    return aimedUse(this.plan(), this.release(), this.target(), this.distances());
  }
}
