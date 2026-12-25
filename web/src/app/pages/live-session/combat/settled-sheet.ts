import { effect, untracked } from '@angular/core';

import type { CombatState } from '../../../core/combat/combat-state';
import { sheetWindow } from '../../../core/combat/reactions';

/**
 * A question's sheet is settled when it has nothing left to ask: it shows its result, its window is gone, or it passed by
 * itself. A settled sheet closes when another question waits for this player, and the page opens that one; with none it
 * stays, for "Fechar". A sheet says it is not settled while a question, a call, a throw-back or a held roll is in it, so
 * what was typed there is never lost. Call it in the sheet's injection context.
 */
export function givesWayWhenSettled(
  sheet: { close(): void },
  state: CombatState,
  asked: () => string,
  settled: () => boolean,
): void {
  effect(() => {
    const e = state.encounter();
    if (!e || !settled()) {
      return;
    }
    const next = sheetWindow(e);
    if (next && next.id !== asked()) {
      untracked(() => sheet.close());
    }
  });
}
