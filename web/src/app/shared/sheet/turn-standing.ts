import { inject } from '@angular/core';
import { MatBottomSheetRef } from '@angular/material/bottom-sheet';
import { MatDialogRef } from '@angular/material/dialog';

import { FightSheets } from './fight-sheets';

/**
 * Where a sheet of a fight stands, as the turn's end asks it:
 * - `unsent`: something is still to be sent, so it closes and the page says the turn passed;
 * - `waits`: a request is in the air, a held d20 asks or a damage is still to roll, so it stays until that is settled;
 * - `result`: it shows what happened, so it closes with no word;
 * - `apart`: the turn does not end it (a window, an offer, a notice of what the master undid);
 * - `detail`: a description over another sheet, which goes with that one.
 */
export type Standing = 'unsent' | 'waits' | 'result' | 'apart' | 'detail';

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
