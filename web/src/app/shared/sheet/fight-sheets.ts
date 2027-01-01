import { inject, Injectable } from '@angular/core';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MatDialog } from '@angular/material/dialog';
import type { Observable } from 'rxjs';

import { type Encounter, EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { RollAnimator } from '../roll-overlay/roll-animator';
import type { Standing } from './turn-standing';

/** The fight on screen, as its sheets know it: `''` when there is none or it is over. */
export function fightOn(e: Encounter | null): string {
  return e && e.status !== EncounterStatus.ENDED ? e.id : '';
}

/**
 * Where the sheets and dialogs of a fight are opened, the player's and the master's: `dialog` and `bottomSheet` take the place of
 * `MatDialog` and `MatBottomSheet` there, and what they opened closes when that fight ends or is no longer the one on screen
 * (`show`), also with an answer on its way. A change inside the same fight closes nothing. The log, the XP and the highlights are
 * not sheets of a turn and open with Angular's own.
 */
@Injectable({ providedIn: 'root' })
export class FightSheets {
  private readonly animator = inject(RollAnimator);
  private readonly open = new Set<() => void>();
  private fight = '';

  readonly dialog: MatDialog;
  readonly bottomSheet: MatBottomSheet;

  constructor() {
    const material = inject(MatDialog);
    const sheets = inject(MatBottomSheet);
    this.dialog = {
      open: (...args: Parameters<MatDialog['open']>) => {
        const ref = material.open(...args);
        this.hold(() => ref.close?.(), ref.afterClosed());
        return ref;
      },
      get openDialogs() {
        return material.openDialogs;
      },
    } as unknown as MatDialog;
    this.bottomSheet = {
      open: (...args: Parameters<MatBottomSheet['open']>) => {
        const ref = sheets.open(...args);
        this.hold(() => ref.dismiss?.(), ref.afterDismissed());
        return ref;
      },
      get _openedBottomSheetRef() {
        return sheets._openedBottomSheetRef;
      },
    } as unknown as MatBottomSheet;
  }

  /** The fight on screen now (`fightOn`). */
  show(fight: string): void {
    if (this.fight && this.fight !== fight) {
      // Each close removes itself from the set.
      [...this.open].forEach((close) => close());
    }
    this.fight = fight;
  }

  /** For what is asked now and opens after a read: whether the fight it was asked in is still the one on screen. */
  same(): () => boolean {
    const asked = this.fight;
    return () => this.fight === asked;
  }

  /**
   * The dice of a roll sheet, taken when it is built: a throw answered after its fight is over is not shown. The encounter such
   * an answer carries is dropped by `CombatState.apply`.
   */
  rollDice(): Pick<RollAnimator, 'play'> {
    const same = this.same();
    return {
      play: (show) => {
        if (same()) {
          this.animator.play(show);
        }
      },
    };
  }

  private readonly told = new WeakMap<object, { standing: () => Standing; close?: () => void }>();

  /** What a sheet says of itself (`sheetStands`), by its dialog's or bottom sheet's ref. */
  tell(ref: object, standing: () => Standing, close?: () => void): void {
    this.told.set(ref, { standing, close });
  }

  standingOf(ref: object): Standing | undefined {
    return this.told.get(ref)?.standing();
  }

  private hold(close: () => void, closed: Observable<unknown> | undefined): void {
    this.open.add(close);
    closed?.subscribe({ complete: () => this.open.delete(close) });
  }
}
