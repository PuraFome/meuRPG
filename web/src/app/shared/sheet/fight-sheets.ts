import { computed, effect, inject, Injectable, signal, untracked } from '@angular/core';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MatDialog } from '@angular/material/dialog';
import type { Observable } from 'rxjs';

import { type Encounter, EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { playsTurn } from '../../core/combat/joint-turn';
import { sameTurn, turnSeen, wentBack } from '../../core/combat/turn-left';
import { RollAnimator } from '../roll-overlay/roll-animator';

/**
 * Where a sheet of a fight stands, as the turn's end asks it:
 * - `unsent`: something is still to be sent, so it closes and the page says the turn passed;
 * - `waits`: a request is in the air, a held d20 asks or a damage is still to roll, so it stays until that is settled;
 * - `result`, `settled`: it shows what happened, or has nothing left to do or to read, so it closes with its turn, with no word;
 * - `apart`: the turn does not end it (a window, an offer, a notice of what the master undid);
 * - `detail`: a spell's description over another sheet, which goes with that one.
 */
export type Standing = 'unsent' | 'waits' | 'result' | 'settled' | 'apart' | 'detail';

/** The turn on screen, as a player's page reads it. */
export type SeenTurn = ReturnType<typeof playerTurn>;

export function playerTurn(e: Encounter) {
  const turn = turnSeen(e);
  return {
    ...turn,
    /** Somebody the player plays may still act in it. */
    mine: playsTurn(e),
    /** Whether it comes before `held` in the order: an undo. */
    back: (held: typeof turn) => wentBack(held, e),
  };
}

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
  /** Where it stood at the last look: a result that has just come belongs to the turn on screen. */
  was: Standing | null;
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
 * or a damage to roll stays until that is settled, and one with a result closes with no word, by the turn that showed it (a
 * late result belongs to the turn on screen when it comes). A turn that goes back (an undo) did not pass. A description
 * over a sheet goes with it.
 */
@Injectable({ providedIn: 'root' })
export class FightSheets {
  private readonly animator = inject(RollAnimator);
  private readonly open = signal<readonly Held[]>([]);
  private readonly turn = signal<SeenTurn | null>(null);
  /** The turn the sheets are judged by: the combat may already hold the next one. */
  readonly turnKey = computed(() => `${this.turn()?.round}:${this.turn()?.currentId}`);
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
    if (standing === 'apart' || standing === 'detail') {
      held.turn = null;
      held.over = false;
      held.was = standing;
      return;
    }
    this.follow(held, turn, standing);
    if (held.over && standing !== 'waits') {
      this.shutWithDetails(held);
      if (standing === 'unsent') {
        this.passed();
      }
    }
  }

  /** The turn the sheet belongs to, and whether that one is over. */
  private follow(held: Held, turn: SeenTurn, standing: Standing): void {
    const came = standing === 'result' && held.was !== 'result';
    held.was = standing;
    if (!held.turn || came) {
      held.turn = turn.mine || standing === 'result' || standing === 'settled' ? turn : null;
      held.over = false;
    } else {
      const same = sameTurn(held.turn, turn);
      held.over = same ? held.turn.mine && !turn.mine : !turn.back(held.turn);
      // The latest read of the same turn is kept: a joint turn's members may arrive late.
      held.turn = same && !held.over ? turn : held.turn;
    }
  }

  /** The descriptions over it go first, so the focus ends where its own closing sends it. */
  private shutWithDetails(held: Held): void {
    const all = untracked(this.open);
    for (const above of all.slice(all.indexOf(held) + 1)) {
      if (this.told.get(above.ref)?.standing() !== 'detail') {
        break;
      }
      this.shut(above);
    }
    this.shut(held);
  }

  private shut(held: Held): void {
    this.drop(held);
    (this.told.get(held.ref)?.close ?? held.close)();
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
      was: null,
    };
    this.open.update((all) => [...all, held]);
    // Closing by itself, it is no longer judged, however long it takes to leave the screen.
    const leaving = ref as Partial<Record<'close' | 'dismiss', (result?: unknown) => void>>;
    for (const name of ['close', 'dismiss'] as const) {
      const real = leaving[name]?.bind(ref);
      if (real) {
        leaving[name] = (result) => {
          this.drop(held);
          real(result);
        };
      }
    }
    closed?.subscribe({ complete: () => this.drop(held) });
  }

  private drop(held: Held): void {
    this.open.update((all) => all.filter((h) => h !== held));
  }
}
