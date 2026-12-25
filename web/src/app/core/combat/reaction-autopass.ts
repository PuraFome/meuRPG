import type { ReactionWindow } from '../../../gen/meurpg/play/v1/combat_pb';
import { AUTO_PASS_SECONDS, ROLLING_WAIT_SECONDS, clockText } from './reaction-clock';
import { beginningWait } from './release-mark';
import { noteRead, openedMs, passesAlone, waitSecondsLeft } from './wait-age';

export { AUTO_PASS_SECONDS, ROLLING_WAIT_SECONDS, clockText };

const MS_PER_SECOND = 1000;

/** Where a UUID keeps its version and variant digits ("xxxxxxxx-xxxx-Vxxx-Nxxx-xxxxxxxxxxxx"). */
const UUID_VERSION_AT = 14;
const UUID_VARIANT_AT = 19;
const HEX_MAX = 15;
const HEX = 16;
/** The last group of a UUID: 12 hex digits, which hold a Unix time in milliseconds. */
const TAIL_AT = 24;
const TAIL_DIGITS = 12;
const TAIL_RANGE = HEX ** TAIL_DIGITS;

/**
 * The idempotency key of the automatic pass of a window whose turn came at `startMs` (`openedMs`): two tabs, or a retry, never
 * answer twice, and a window asked again (an undo) is a new pass. The server takes only a UUID as a key, so it is the window's own
 * id with every hex digit flipped, but the version and variant ones, and then its last 12 digits XOR the start written as 12 hex
 * digits (`autopass.Key` on the server).
 */
export function autoPassKey(windowId: string, startMs: number): string {
  const flipped = windowId
    .toLowerCase()
    .replace(/[0-9a-f]/g, (d, at: number) =>
      at === UUID_VERSION_AT || at === UUID_VARIANT_AT
        ? d
        : (HEX_MAX - parseInt(d, HEX)).toString(HEX),
    );
  const start = (startMs % TAIL_RANGE).toString(HEX).padStart(TAIL_DIGITS, '0');
  return flipped.replace(/[0-9a-f]/g, (d, at: number) =>
    at < TAIL_AT ? d : (parseInt(d, HEX) ^ parseInt(start[at - TAIL_AT], HEX)).toString(HEX),
  );
}

/**
 * The master's clock of the automatic pass, over the windows the server gave a start (`opened_at`): the time is the server's
 * (`waitSecondsLeft`), so a reload, a re-read or another tab counts the same. In memory: only what was sent and what the master holds.
 */
export class AutoPassClock {
  private readonly waiting = new Map<string, ReactionWindow>();
  private readonly sent = new Set<string>();
  /** The windows the master is answering on this screen (`hold`), also while they stop waiting for a moment. */
  private holding: ReadonlySet<string> = new Set();
  /** When the master went back from each window he was answering: from here it waits at least `AUTO_PASS_SECONDS`. */
  private readonly wentBack = new Map<string, number>();

  /**
   * The windows this screen does not pass from `now` on, for the master is answering them. Their time runs on all the same (another screen
   * of the master's passes them when it ends), and `secondsLeft` says it. One that leaves the list waits at least the 30 s
   * of a first look, so the master can act on the window he was holding.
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
        this.forget(id);
        this.waiting.delete(id);
      }
    }
    for (const w of waiting) {
      const before = this.waiting.get(w.id);
      // Another start is a new wait: what was sent or given back for the old one does not count.
      if (before && openedMs(before) !== openedMs(w)) {
        this.forget(w.id);
      }
      this.waiting.set(w.id, w);
    }
  }

  private forget(windowId: string): void {
    this.sent.delete(windowId);
    this.wentBack.delete(windowId);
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

  /** The windows whose time is up and were not passed yet, each with its key: returned once for each wait. One the master's release is beginning the wait of waits for that call (checked again on the next tick). */
  due(now: number, mono: number): { readonly id: string; readonly key: string }[] {
    const due: { id: string; key: string }[] = [];
    for (const [id, w] of this.waiting) {
      if (
        !this.sent.has(id) &&
        !this.holding.has(id) &&
        !beginningWait(id) &&
        this.secondsLeft(id, now, mono) === 0
      ) {
        this.sent.add(id);
        due.push({ id, key: autoPassKey(id, openedMs(w) ?? 0) });
      }
    }
    return due;
  }

  /** A pass that failed for a reason that is not a refusal (the network): its window may be sent again. */
  release(windowId: string): void {
    this.sent.delete(windowId);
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
