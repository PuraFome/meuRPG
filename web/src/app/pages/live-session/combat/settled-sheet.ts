import { DestroyRef, effect, inject, untracked } from '@angular/core';

import {
  type Encounter,
  ReactionKind,
  type ReactionWindow,
  type ReadiedKind,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { dieBeforeWindow, needsOwnD20, ownDie } from '../../../core/combat/die-first';
import type { ReleaseAsking } from '../../../core/combat/release-question';
import type { CombatState } from '../../../core/combat/combat-state';

/**
 * A question's sheet is settled when it has nothing left to ask: it shows its result, its window or offer is gone, or it
 * passed by itself. A settled sheet closes when another question waits for this player (`state.questions`), and the host
 * of that question opens it; with none it stays, for "Fechar". A sheet says it is not settled while a question, a call, a
 * throw-back or a held roll is in it, so what was typed there is never lost. Call it in the sheet's injection context.
 */
export function givesWayWhenSettled(
  sheet: { close(): void },
  state: CombatState,
  settled: () => boolean,
): void {
  effect(() => {
    state.encounter();
    if (settled() && state.questions.waits()) {
      untracked(() => sheet.close());
    }
  });
}

/** A question's sheet that still asks for a roll gives way to a weapon die that goes before it (`core/combat/die-first.ts`):
 * it closes, and its host asks it again once the die is gone. Call it in the sheet's injection context. */
export function givesWayToDie(
  sheet: { close(): void },
  state: CombatState,
  behind: (e: Encounter) => boolean,
): void {
  effect(() => {
    const e = state.encounter();
    if (e && behind(e)) {
      untracked(() => sheet.close());
    }
  });
}

/** `givesWayToDie` for the sheet of a window: it closes while it still `asks` and a die comes before its question. */
export function givesWindowWayToDie(
  sheet: { close(): void },
  state: CombatState,
  window: () => ReactionWindow,
  asks: () => boolean,
): void {
  givesWayToDie(sheet, state, (e) => asks() && !!dieBeforeWindow(e, window()));
}

/** `givesWayToDie` for a readied action's window: it closes while its release is not sent, with no call in the air, and
 * the die is not that release's. */
export function givesReleaseWayToDie(
  sheet: { close(): void },
  data: {
    readonly state: CombatState;
    readonly window: Pick<ReactionWindow, 'reactorId'>;
    readonly readied?: { readonly kind: ReadiedKind; readonly actionKey: string };
  },
  release: ReleaseAsking,
  stage: () => string,
  busy: () => boolean,
): void {
  givesWayToDie(sheet, data.state, (e) => {
    const unsent = (stage() === 'ask' || stage() === 'roll') && !busy() && !release.inAir();
    if (!unsent) {
      return false;
    }
    const hits = data.readied?.actionKey === data.state.readiedAttackSpell();
    if (!needsOwnD20(ReactionKind.READIED, data.readied?.kind, hits)) {
      return false;
    }
    const die = ownDie(e, data.window.reactorId);
    return !!die && !release.owns(die, e);
  });
}

/** For a sheet that no host holds the screen for (the player opened it for their own action): it takes the screen while
 * `holds` says so, so no question opens over it. Call it in the sheet's injection context. */
export function holdsQuestionWhile(state: CombatState, holds: () => boolean): void {
  let release: (() => void) | null = null;
  const drop = () => {
    release?.();
    release = null;
  };
  effect(() => {
    const on = holds();
    untracked(() => {
      if (on) {
        release ??= state.questions.take();
      } else {
        drop();
      }
    });
  });
  inject(DestroyRef).onDestroy(drop);
}
