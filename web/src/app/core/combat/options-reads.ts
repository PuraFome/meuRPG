import { computed, signal } from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';

import { backoffDelay } from '../play/live-stream';

/** The refusals the same question cannot change: after one, nothing is asked until the combat changes. */
const FINAL: ReadonlySet<Code> = new Set([
  Code.NotFound,
  Code.PermissionDenied,
  Code.Unauthenticated,
  Code.FailedPrecondition,
  Code.InvalidArgument,
]);

/** A failed read worth asking again. */
export function askAgain(err: unknown): boolean {
  return !FINAL.has(ConnectError.from(err).code);
}

/**
 * What the reads of turn options share: each question is numbered, and the state settles until the last one is answered.
 * A read can fail (a gateway, a deadline, the database for a moment) while the live connection stays, and then nothing
 * else asks until the combat changes: so it is asked again after a growing wait (`backoffDelay`), or at once with
 * `retry`. One request at a time, none while the page is hidden, and at once when it comes back.
 */
export abstract class OptionsReads {
  /** The number of the last question asked, and of the answer on screen. */
  private readonly asked = signal(0);
  protected readonly shown = signal(0);
  /**
   * A newer question is out than the answer on screen, or it failed and waits to be asked again: what is on screen may
   * be missing or from before the last change of the combat (an action just spent).
   */
  readonly settling = computed(() => this.asked() > this.shown());
  /** The combat revision the answers on screen were asked at. */
  readonly revision = signal(0);
  /** The turn the last question was asked in (`turnOf`). */
  protected turn = '';
  /** How many waits went by since the last answer. */
  protected waits = 0;
  private timer?: ReturnType<typeof setTimeout>;
  private again?: () => void;

  private readonly shownAgain = () => {
    clearTimeout(this.timer);
    this.retry();
  };

  /** A new question: what waited is dropped. */
  protected ask(): number {
    this.stop();
    const mine = this.asked() + 1;
    this.asked.set(mine);
    return mine;
  }

  protected latest(mine: number): boolean {
    return mine === this.asked();
  }

  /** The question `mine` has its answer. */
  protected settle(mine: number): void {
    this.shown.set(mine);
    if (this.latest(mine)) {
      this.waits = 0;
    }
  }

  protected askLater(run: () => void): void {
    this.again = run;
    document.addEventListener('visibilitychange', this.shownAgain);
    if (document.visibilityState !== 'hidden') {
      this.timer = setTimeout(() => this.retry(), backoffDelay(this.waits++));
    }
  }

  /** What failed is asked again at once (the live connection is back), unless the page is hidden. */
  retry(): void {
    if (document.visibilityState === 'hidden') {
      return;
    }
    const run = this.again;
    this.stop();
    run?.();
  }

  private stop(): void {
    clearTimeout(this.timer);
    document.removeEventListener('visibilitychange', this.shownAgain);
    this.again = undefined;
  }

  clear(): void {
    this.settle(this.ask());
    this.turn = '';
  }
}
