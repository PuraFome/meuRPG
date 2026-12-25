import { type ElementRef, effect, untracked } from '@angular/core';

import type { CastWaitWatch } from '../../core/combat/cast-wait';

/**
 * What a sheet does as its wait goes on: it closes when the fight ends, and the master's closes as soon as the wait ends;
 * the close button (`button`) takes the focus as the sheet starts to wait and again when the answer comes. Call it where
 * there is an injection context.
 */
export function followCastWait(
  wait: CastWaitWatch,
  sheet: {
    readonly master: boolean;
    readonly close: () => void;
    readonly button: () => ElementRef<HTMLElement> | undefined;
  },
): void {
  effect(() => {
    const state = wait.state();
    if (!state) {
      return;
    }
    if (state.kind === 'ended' || (sheet.master && state.kind !== 'waiting')) {
      untracked(sheet.close);
    } else if (state.kind !== 'question') {
      sheet.button()?.nativeElement.focus();
    }
  });
}
