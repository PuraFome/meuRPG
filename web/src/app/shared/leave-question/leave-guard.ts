import type { CanDeactivateFn } from '@angular/router';

/** A page that can be asked whether it is fine to leave it (see `LeaveQuestion`). */
export interface AsksBeforeLeaving {
  confirmLeave(): boolean | Promise<boolean>;
}

export const askBeforeLeaving: CanDeactivateFn<AsksBeforeLeaving> = (page) => page.confirmLeave();
