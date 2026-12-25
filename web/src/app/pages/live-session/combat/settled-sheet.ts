import { DestroyRef, effect, inject, untracked } from '@angular/core';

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
