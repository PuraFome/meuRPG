import { inject } from '@angular/core';
import { MatBottomSheetRef } from '@angular/material/bottom-sheet';
import { MatDialogRef } from '@angular/material/dialog';

import { FightSheets, type Standing } from './fight-sheets';

/**
 * Tells `FightSheets` where this sheet stands, and how it closes (its own `close`, so what it answers goes with it). Call
 * it in the sheet's injection context.
 */
export function sheetStands(standing: () => Standing, close?: () => void): void {
  const ref =
    inject<object>(MatDialogRef, { optional: true }) ??
    inject<object>(MatBottomSheetRef, { optional: true });
  if (ref) {
    inject(FightSheets).tell(ref, standing, close);
  }
}

/** A sheet that sends one thing: it waits while `waits`, shows its result once `done`, and is unsent otherwise. */
export function sheetSends(
  waits: () => unknown,
  close: () => void,
  done: () => unknown = () => false,
): void {
  sheetStands(() => (waits() ? 'waits' : done() ? 'result' : 'unsent'), close);
}
