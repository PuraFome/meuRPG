import type { ReactionWindow } from '../../../gen/meurpg/play/v1/combat_pb';
import { AUTO_PASS_SECONDS, ROLLING_WAIT_SECONDS, clockText } from './reaction-clock';
import { noteRead, openedMs, passesAlone, waitSecondsLeft } from './wait-age';

export { AUTO_PASS_SECONDS, ROLLING_WAIT_SECONDS, clockText };

const MS_PER_SECOND = 1000;

/**
 * The master's clock of the automatic pass, over the windows the server gave a start (`opened_at`): the time is the server's
 * (`waitSecondsLeft`), so a reload, a re-read or another tab counts the same. It only counts: the server passes the window. In
 * memory: only what the master holds.
 */
export class AutoPassClock {
  private readonly waiting = new Map<string, ReactionWindow>();
  /** The windows the master is answering on this screen (`hold`), also while they stop waiting for a moment. */
  private holding: ReadonlySet<string> = new Set();
  /** When the master went back from each window he was answering: from here it waits at least `AUTO_PASS_SECONDS`. */
  private readonly wentBack = new Map<string, number>();

  /**
   * The windows the master is answering on this screen, from `now` on. Their time runs on all the same, and `secondsLeft` says it
   * (the server holds the pass while his step is reported open). One that leaves the list counts at least the 30 s of a first
   * look, so the master can act on the window he was holding.
   */
  hold(windowIds: ReadonlySet<string>, now: number): void {
    for (const id of this.holding) {
      if (!windowIds.has(id) && this.waiting.has(id)) {
        this.wentBack.set(id, now);
      }
    }
    for (const id of windowIds) {
      this.wentBack.delete(id);
    }
    this.holding = windowIds;
  }

  /** Looks at the windows as last read (`mono` stamps a read not stamped yet): forgets the gone ones, takes the ones with a clock. */
  sync(windows: readonly ReactionWindow[], mono: number): void {
    const waiting = windows.filter(passesAlone);
    noteRead(waiting, mono);
    const ids = new Set(waiting.map((w) => w.id));
    for (const id of [...this.waiting.keys()]) {
      if (!ids.has(id)) {
        this.wentBack.delete(id);
        this.waiting.delete(id);
      }
    }
    for (const w of waiting) {
      const before = this.waiting.get(w.id);
      // Another start is a new wait: what was given back for the old one does not count.
      if (before && openedMs(before) !== openedMs(w)) {
        this.wentBack.delete(w.id);
      }
      this.waiting.set(w.id, w);
    }
  }

  /** The seconds left of a window (rounded up, never below 0), or `null` for one with no clock. */
  secondsLeft(windowId: string, now: number, mono: number): number | null {
    const w = this.waiting.get(windowId);
    const left = w ? waitSecondsLeft(w, mono) : null;
    const back = this.wentBack.get(windowId);
    if (left === null || back === undefined) {
      return left;
    }
    const firstLook = Math.ceil(AUTO_PASS_SECONDS - (now - back) / MS_PER_SECOND);
    return Math.max(left, Math.min(AUTO_PASS_SECONDS, Math.max(0, firstLook)));
  }

  /** Whether any window has a clock. */
  running(): boolean {
    return this.waiting.size > 0;
  }
}

/** "Passa sozinho em 24 s". */
export function autoPassText(seconds: number): string {
  return `Passa sozinho em ${seconds} s`;
}

/** What the player reads on their own prompt: "Se você não responder, passa sozinho em 24 s.". */
export function playerAutoPassText(seconds: number): string {
  return `Se você não responder, passa sozinho em ${seconds} s.`;
}

/** The master's card while the player rolls: "Rolando… passa sozinho em 1 min 52 s". */
export function rollingText(seconds: number): string {
  return `Rolando… ${autoPassText(seconds).toLowerCase()}`;
}

/** What the player reads once they are rolling, in both steps: how long the table waits for the die. */
export function playerRollingText(seconds: number): string {
  return `Você está rolando: a mesa espera ${clockText(seconds)}. Depois disso a reação passa sozinha.`;
}

/** What the player of a readied action reads once they are choosing its targets: the table waits the longer time. */
export function playerChoosingText(seconds: number): string {
  return `Você está escolhendo: a mesa espera ${clockText(seconds)}. Depois disso, passa sozinho.`;
}
