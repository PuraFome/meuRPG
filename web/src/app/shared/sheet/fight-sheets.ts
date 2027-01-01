import { effect, inject, Injectable, signal, untracked } from '@angular/core';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MatDialog } from '@angular/material/dialog';
import type { Observable } from 'rxjs';

import { type Encounter, EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { sameTurn, type turnSeen } from '../../core/combat/turn-left';
import { RollAnimator } from '../roll-overlay/roll-animator';
import type { Standing } from './turn-standing';

/** The turn on screen, as a player's page reads it. */
export type SeenTurn = ReturnType<typeof turnSeen>;

/** A sheet or dialog on screen, and the turn it belongs to. */
interface Held {
  readonly ref: object;
  /** It asks to be answered (a reaction, an offer): the turn's end is not what ends it. */
  readonly alert: boolean;
  readonly close: () => void;
  /** The turn it was opened for, or showed its result in; `null` until the player's own turn comes. */
  turn: SeenTurn | null;
  /** That turn is over: it closes as soon as nothing in it waits. */
  over: boolean;
}

/** The fight on screen, as its sheets know it: `''` when there is none or it is over. */
export function fightOn(e: Encounter | null): string {
  return e && e.status !== EncounterStatus.ENDED ? e.id : '';
}

/**
 * Where the sheets and dialogs of a fight are opened, the player's and the master's: `dialog` and `bottomSheet` take the place of
 * `MatDialog` and `MatBottomSheet` there, and what they opened closes when that fight ends or is no longer the one on screen
 * (`show`), also with an answer on its way. The log, the XP and the highlights are not sheets of a turn and open with Angular's
 * own.
 *
 * On a player's page what they opened also closes when the turn it was opened for passes (opened off turn: when the player's
 * own turn has come and passed), as `Standing` says: one with something unsent tells `passed`, one with a request, a held d20
 * or a damage to roll stays until that is settled, and one with a result closes with no word, by the turn that showed it.
 */
@Injectable({ providedIn: 'root' })
export class FightSheets {
  private readonly animator = inject(RollAnimator);
  private readonly open = signal<readonly Held[]>([]);
  private readonly turn = signal<SeenTurn | null>(null);
  private passed: () => void = () => undefined;
  private fight = '';

  readonly dialog: MatDialog;
  readonly bottomSheet: MatBottomSheet;

  constructor() {
    const material = inject(MatDialog);
    const sheets = inject(MatBottomSheet);
    this.dialog = {
      open: (...args: Parameters<MatDialog['open']>) => {
        const ref = material.open(...args);
        this.hold(ref, args[1]?.role, () => ref.close?.(), ref.afterClosed());
        return ref;
      },
      get openDialogs() {
        return material.openDialogs;
      },
    } as unknown as MatDialog;
    this.bottomSheet = {
      open: (...args: Parameters<MatBottomSheet['open']>) => {
        const ref = sheets.open(...args);
        const role = (args[1] as { role?: string } | undefined)?.role;
        this.hold(ref, role, () => ref.dismiss?.(), ref.afterDismissed());
        return ref;
      },
      get _openedBottomSheetRef() {
        return sheets._openedBottomSheetRef;
      },
    } as unknown as MatBottomSheet;
    effect(() => {
      const turn = this.turn();
      for (const held of this.open()) {
        const standing = this.told.get(held.ref)?.standing() ?? (held.alert ? 'apart' : 'unsent');
        untracked(() => this.judge(held, turn, standing));
      }
    });
  }

  /**
   * The fight on screen now (`fightOn`), and the turn as a player reads it: `null` on the master's page and with no turn
   * running, where no turn closes anything. `passed` says that a sheet with something unsent closed.
   */
  show(fight: string, turn: SeenTurn | null = null, passed: () => void = () => undefined): void {
    if (this.fight && this.fight !== fight) {
      // Each close removes itself from the list.
      untracked(this.open).forEach((held) => held.close());
    }
    this.fight = fight;
    this.passed = passed;
    this.turn.set(turn);
  }

  private judge(held: Held, turn: SeenTurn | null, standing: Standing): void {
    if (!turn || !untracked(this.open).includes(held)) {
      return;
    }
    if (standing === 'apart') {
      held.turn = null;
      held.over = false;
      return;
    }
    if (!held.turn) {
      held.turn = turn.mine || standing === 'result' ? turn : null;
    } else if (!held.over) {
      // The latest read of the same turn is kept: a joint turn's members may arrive late.
      held.over = !sameTurn(held.turn, turn);
      held.turn = held.over ? held.turn : turn;
    }
    if (held.over && standing !== 'waits') {
      this.drop(held);
      (this.told.get(held.ref)?.close ?? held.close)();
      if (standing === 'unsent') {
        this.passed();
      }
    }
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

  private hold(
    ref: object,
    role: string | undefined,
    close: () => void,
    closed: Observable<unknown> | undefined,
  ): void {
    const turn = untracked(this.turn);
    const held: Held = {
      ref,
      alert: role === 'alertdialog',
      close,
      turn: turn?.mine ? turn : null,
      over: false,
    };
    this.open.update((all) => [...all, held]);
    closed?.subscribe({ complete: () => this.drop(held) });
  }

  private drop(held: Held): void {
    this.open.update((all) => all.filter((h) => h !== held));
  }
}
