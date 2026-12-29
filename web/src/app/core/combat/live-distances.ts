/**
 * What an open sheet follows while the fight goes on: each target's mode, distance and what blocks it, and without a map
 * who is beside whom and the distances, come from the options as they are now, not from the copy made when the sheet opened.
 */

import { type Signal, type WritableSignal, effect, linkedSignal } from '@angular/core';

import type { AttackDistanceOption, TargetInReach } from '../../../gen/meurpg/play/v1/combat_pb';

/** The targets of one attack or spell with the distances that may be said for them. */
export interface DistanceList {
  readonly targets: readonly TargetInReach[];
  readonly distances: readonly AttackDistanceOption[];
}

/** Without a map the list says distances; one that lost them is not this spell's any more. */
function usable(base: DistanceList, now: DistanceList | null | undefined): now is DistanceList {
  return !!now && !(base.distances.length && !now.distances.length);
}

/** The copy, followed by the live list. A list or a target the live one no longer has keeps what was last read. */
export function followDistances(
  copy: DistanceList,
  live: (() => DistanceList | null | undefined) | undefined,
): Signal<DistanceList> {
  return linkedSignal<DistanceList | null | undefined, DistanceList>({
    source: () => live?.(),
    computation: (now, previous) => {
      const base = previous?.value ?? copy;
      if (!usable(base, now)) {
        return base;
      }
      return {
        distances: now.distances,
        targets: base.targets.map(
          (t) => now.targets.find((x) => x.combatantId === t.combatantId) ?? t,
        ),
      };
    },
  });
}

/** As `followDistances`, but the list itself is the live one: a new target appears and one gone leaves. */
export function followList(
  copy: DistanceList,
  live: (() => DistanceList | null | undefined) | undefined,
): Signal<DistanceList> {
  return linkedSignal<DistanceList | null | undefined, DistanceList>({
    source: () => live?.(),
    computation: (now, previous) => {
      const base = previous?.value ?? copy;
      return usable(base, now) ? { targets: now.targets, distances: now.distances } : base;
    },
  });
}

/** What an open sheet shows of the options: live until what it sends is on its way or accepted, then as it was sent. */
export function liveUntilSent<T>(live: () => T, sent: () => boolean): Signal<T> {
  return linkedSignal<{ readonly now: T } | null, T>({
    source: () => (sent() ? null : { now: live() }),
    computation: (read, previous) => (read ? read.now : previous ? previous.value : live()),
  });
}

/** What a sheet says when the pick it had is offered no more. */
export const TARGET_GONE = 'O alvo escolhido não pode mais ser escolhido. Escolha outro.';

/** While `follows`, a pick that the rows offer no more goes and `gone` says it: nothing else is chosen for it. Call in an
 * injection context. */
export function dropUnoffered(
  rows: () => readonly { readonly id: string; readonly blocked: string }[],
  picked: WritableSignal<string | null>,
  follows: () => boolean,
  gone: (id: string) => void,
): void {
  effect(() => {
    const id = picked();
    if (id !== null && follows() && !rows().some((r) => r.id === id && !r.blocked)) {
      picked.set(null);
      gone(id);
    }
  });
}
