/**
 * What an open "Agarrar", "Empurrar" or "Escapar" sheet follows while the turn's options change under it, until its roll
 * is sent: the targets, the maneuver, what each check rolls and who holds the character. Call in the sheet's injection
 * context.
 */

import {
  type Signal,
  type WritableSignal,
  computed,
  effect,
  signal,
  untracked,
} from '@angular/core';

import { skillChoices } from '../../../../core/combat/contest-view';
import { TARGET_GONE, liveUntilSent } from '../../../../core/combat/live-distances';
import type { ContestSkill } from '../../../../../gen/meurpg/play/v1/contest_types_pb';
import { type ContestSheetData, maneuverWarned, targetRowsOf } from './contest-sheet-view';

/** The sheet's own state that the options are followed for. */
export interface ContestChoice {
  readonly busy: Signal<boolean>;
  /** The contest that was started, or `''`. */
  readonly started: Signal<string>;
  /** The d20 is kept for a question. */
  readonly held: () => unknown;
  readonly targetId: WritableSignal<string | null>;
  readonly maneuverKey: WritableSignal<string>;
  readonly skill: WritableSignal<ContestSkill>;
  readonly rolling: WritableSignal<boolean>;
  readonly error: WritableSignal<string>;
}

export class ContestFollow {
  /** The start got no answer: the sheet stays as it was sent. */
  readonly lost = signal(false);
  private readonly sent = computed(
    () => this.s.busy() || this.lost() || !!this.s.started() || !!this.s.held(),
  );
  readonly reading = computed(() => !this.sent() && this.data.reading());
  /** The id of the line that turns the roll off, while it is said. */
  readonly offBy = computed(() => (this.reading() ? 'contest-reading' : ''));
  readonly attack = liveUntilSent(() => this.data.attack?.(), this.sent);
  readonly holderId = liveUntilSent(() => this.data.holderId?.(), this.sent);
  /** An escape with nobody holding the character any more: there is nothing to roll against. */
  readonly unheld = liveUntilSent(
    () => this.data.holderId?.() === '',
    () => this.sent() || this.data.reading(),
  );
  private readonly escapes = liveUntilSent(() => this.data.escape?.() ?? [], this.sent);
  readonly options = computed(() => skillChoices(this.escapes()));
  readonly rows = computed(() =>
    targetRowsOf(this.attack(), this.data.state.encounter()?.combatants ?? [], this.data.master),
  );

  constructor(
    private readonly data: ContestSheetData,
    private readonly s: ContestChoice,
  ) {
    this.followTarget();
    this.followManeuver();
    this.startOnBest();
  }

  /** The target tapped on the map starts chosen; with no tap the first one within the rules, as the board draws it. A pick
   * that the options offer no more goes, back to the targets, and is never replaced by another creature. */
  private followTarget(): void {
    let opened = false;
    effect(() => {
      const rows = this.rows();
      const read = !this.reading();
      if (this.sent()) {
        return;
      }
      untracked(() => {
        const id = this.s.targetId();
        if (id === null && !opened) {
          const tapped = rows.find((r) => r.id === this.data.target && !r.blocked);
          // Never a warned one by itself: the master picks it.
          const first = tapped ?? rows.find((r) => !r.blocked && !r.warn);
          opened = !!first;
          this.s.targetId.set(first?.id ?? null);
        } else if (id !== null && read && !rows.some((r) => r.id === id && !r.blocked)) {
          opened = true;
          this.s.targetId.set(null);
          this.s.rolling.set(false);
          this.s.error.set(TARGET_GONE);
        }
      });
    });
  }

  /** A maneuver that can no longer be used goes back to "Só agarrar", and is said. */
  private followManeuver(): void {
    effect(() => {
      const key = this.s.maneuverKey();
      const usable = this.attack()?.maneuvers.some(
        (o) => o.key === key && (o.enabled || maneuverWarned(o, this.data.master)),
      );
      if (key === '' || usable || this.sent() || this.reading()) {
        return;
      }
      untracked(() => {
        this.s.maneuverKey.set('');
        this.s.error.set('O golpe escolhido não pode mais ser usado. Escolha outro.');
      });
    });
  }

  /** The escape starts on the skill that rolls best, once. */
  private startOnBest(): void {
    let started = false;
    effect(() => {
      const best = this.options()[0];
      if (best && !started) {
        started = true;
        this.s.skill.set(best.skill);
      }
    });
  }
}
