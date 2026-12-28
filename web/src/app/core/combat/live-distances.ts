/**
 * What an open sheet follows while the fight goes on: each target's mode, distance and what blocks it, and without a map
 * who is beside whom and the distances, come from the options as they are now, not from the copy made when the sheet opened.
 */

import { type Signal, linkedSignal } from '@angular/core';

import type { AttackDistanceOption, TargetInReach } from '../../../gen/meurpg/play/v1/combat_pb';

/** The targets of one attack or spell with the distances that may be said for them. */
export interface DistanceList {
  readonly targets: readonly TargetInReach[];
  readonly distances: readonly AttackDistanceOption[];
}

function followed(base: DistanceList, now: DistanceList | null | undefined): DistanceList {
  // Without a map the list says distances; one that lost them is not this spell's any more.
  if (!now || (base.distances.length && !now.distances.length)) {
    return base;
  }
  return {
    distances: now.distances,
    targets: base.targets.map((t) => {
      const found = now.targets.find((x) => x.combatantId === t.combatantId);
      return found
        ? {
            ...t,
            state: found.state,
            distanceFt: found.distanceFt,
            tooFar: found.tooFar,
            tooFarDistant: found.tooFarDistant,
            cover: found.cover,
            coverSource: found.coverSource,
            untargetable: found.untargetable,
            notSeen: found.notSeen,
            beside: found.beside,
            atDistance: found.atDistance,
            rollMode: found.rollMode,
            sources: found.sources,
            criticalOnHit: found.criticalOnHit,
          }
        : t;
    }),
  };
}

/** The copy, followed by the live list. A list or a target the live one no longer has keeps what was last read. */
export function followDistances(
  copy: DistanceList,
  live: (() => DistanceList | null | undefined) | undefined,
): Signal<DistanceList> {
  return linkedSignal<DistanceList | null | undefined, DistanceList>({
    source: () => live?.(),
    computation: (now, previous) => followed(previous?.value ?? copy, now),
  });
}
