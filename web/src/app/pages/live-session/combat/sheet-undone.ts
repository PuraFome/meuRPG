import { type Signal, computed, effect, signal, untracked } from '@angular/core';

import type { TurnLeft, TurnLeftLine } from '../../../core/combat/turn-left';
import type { RollUndone } from '../../../core/combat/undone-watch';

/** What a sheet says in place of everything else; `left` when it is the turn that went, so its button is "Fechar". */
export interface SheetNotice extends TurnLeftLine {
  readonly left?: boolean;
}

/**
 * The notice of a player's sheet: its roll was undone (`undone`), or the turn went back while the sheet was open with
 * nothing rolled (`rolled` false). Once said it stays. Call it in an injection context.
 */
export function sheetNotice(of: {
  readonly lead: string;
  readonly undone: Signal<RollUndone | null> | undefined;
  readonly turnLeft: TurnLeft;
  /** Whether something was rolled; `true` for a sheet that is not of the player's turn. */
  readonly rolled: () => boolean;
}): Signal<SheetNotice | null> {
  const atOpen = of.turnLeft.line();
  const left = signal<SheetNotice | null>(null);
  effect(() => {
    const line = of.turnLeft.line();
    untracked(() => {
      if (line && line !== atOpen && !of.rolled()) {
        left.set({ ...line, left: true });
      }
    });
  });
  return computed(() => {
    const u = of.undone?.();
    return u?.kind === 'action' ? { lead: of.lead, rest: u.back } : left();
  });
}
