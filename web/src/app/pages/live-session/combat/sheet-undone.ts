import { type Signal, computed, effect, signal, untracked } from '@angular/core';

import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { turnBanner } from '../../../core/combat/combat-view';
import type { TurnLeft, TurnLeftLine } from '../../../core/combat/turn-left';
import type { RollUndone } from '../../../core/combat/undone-watch';

/** Whether the reader may act in the turn on screen. */
export function readersTurn(e: Encounter | null): boolean {
  return !!e && turnBanner(e).mine;
}

/** What a sheet says in place of everything else; `left` when the turn on screen is not the reader's, so its button is
 * "Fechar". */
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
  readonly mine: () => boolean;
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
    return u?.kind === 'action' ? { lead: of.lead, rest: u.back, left: !of.mine() } : left();
  });
}
