/**
 * The picks of a cast made to fit the list of targets and the slot as they are now: the targets ticked, the darts and
 * rays, and the creatures of the Metamagic options.
 */

import { type TargetRule, pickLimit } from '../../../../core/combat/cast-flow';
import {
  dartsAfterChange,
  keptTargets,
  listedDarts,
  listedPicks,
  picksAfterTargets,
} from './cast-sheet-view';
import type { CastState } from './cast-state';

interface Fits {
  readonly rows: readonly {
    readonly id: string;
    readonly blocked?: string;
    readonly warn?: string;
  }[];
  readonly rule: TargetRule;
  readonly darts: () => number;
}

/** Drops what no longer fits; says whether a pick was dropped. */
export function fitCast(s: CastState, fits: Fits): boolean {
  const listed = new Set(fits.rows.map((t) => t.id));
  const dropped = [fitChosen(s, fits), fitDarts(s, fits), fitMetamagic(s, listed)];
  return dropped.includes(true);
}

function fitChosen(s: CastState, fits: Fits): boolean {
  const ok = new Set(fits.rows.filter((t) => !t.blocked).map((t) => t.id));
  const kept = keptTargets(s.chosen(), ok, pickLimit(fits.rule));
  if (kept) {
    s.chosen.set(kept);
    s.picks.update((p) => picksAfterTargets(p, kept));
  }
  return !!kept;
}

function fitDarts(s: CastState, fits: Fits): boolean {
  if (fits.rule.kind !== 'darts') {
    return false;
  }
  // A blocked card's stepper is off, so nobody could take its darts back.
  const ok = new Set(fits.rows.filter((t) => !t.blocked).map((t) => t.id));
  const left = listedDarts(s.dealt(), ok);
  // Darts place themselves only on a creature within the rules: a warned one is the master's to pick.
  const placed = dartsAfterChange(
    left ?? s.dealt(),
    fits.rows.filter((t) => !t.blocked && !t.warn).map((t) => t.id),
    fits.darts(),
    !!s.cast(),
    pickLimit(fits.rule, fits.darts()),
  );
  const dealt = placed ?? left;
  if (dealt) {
    s.dealt.set(dealt);
  }
  return !!dealt;
}

function fitMetamagic(s: CastState, listed: ReadonlySet<string>): boolean {
  const picks = listedPicks(s.picks(), listed);
  if (picks) {
    s.picks.set(picks);
  }
  return !!picks;
}
