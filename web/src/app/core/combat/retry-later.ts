import { Code, ConnectError } from '@connectrpc/connect';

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

const FIRST_MS = 1000;
const LONGEST_MS = 30_000;

/**
 * A failed read asked again: after 1 s, then twice as long each time, up to 30 s; at once with `now` (the live
 * connection is back). Nothing is asked while the page is hidden: what waits runs as soon as it comes back.
 */
export class RetryLater {
  private timer?: ReturnType<typeof setTimeout>;
  private waits = 0;
  private again?: () => void;

  private readonly shownAgain = () => {
    if (document.visibilityState === 'hidden') {
      clearTimeout(this.timer);
    } else {
      this.now();
    }
  };

  after(run: () => void): void {
    this.stop();
    this.again = run;
    document.addEventListener('visibilitychange', this.shownAgain);
    if (document.visibilityState !== 'hidden') {
      this.timer = setTimeout(() => this.now(), Math.min(FIRST_MS * 2 ** this.waits++, LONGEST_MS));
    }
  }

  /** Runs what waits, if anything does and the page is not hidden. */
  now(): void {
    if (document.visibilityState === 'hidden') {
      return;
    }
    const run = this.again;
    this.stop();
    run?.();
  }

  /** Drops what waits; the next wait goes on growing. */
  stop(): void {
    clearTimeout(this.timer);
    document.removeEventListener('visibilitychange', this.shownAgain);
    this.again = undefined;
  }

  /** Drops what waits and starts over at 1 s. */
  reset(): void {
    this.stop();
    this.waits = 0;
  }
}
