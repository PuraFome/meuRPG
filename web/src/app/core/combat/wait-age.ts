import type { Encounter, ReactionWindow } from '../../../gen/meurpg/play/v1/combat_pb';
import { AUTO_PASS_SECONDS, ROLLING_WAIT_SECONDS } from './reaction-clock';
import { isOpen } from './reactions';

/**
 * How long a window that passes by itself has left, by the server's clock (RN-31): `opened_at` is when its turn came and `open_ms` how long
 * that was at the read; this screen adds only the time since the read, on its monotonic clock (`performance.now()`). The device's clock is
 * never set against the server's. A window with no `opened_at` does not pass and has no clock.
 */

const MS_PER_SECOND = 1000;
const NANOS_PER_MS = 1_000_000;

/** When each read of a window reached this screen: the same object seen again keeps its stamp. */
const stamps = new WeakMap<ReactionWindow, number>();

/** Stamps the windows of a read that just arrived. */
export function noteRead(windows: readonly ReactionWindow[], mono = performance.now()): void {
  for (const w of windows) {
    if (!stamps.has(w)) {
      stamps.set(w, mono);
    }
  }
}

/** Whether the server says the window passes by itself. */
export function passesAlone(w: ReactionWindow): boolean {
  return w.openedAt !== undefined && isOpen(w);
}

/** When the window's turn came, in Unix milliseconds (floored), or `null` for one that never passes. */
export function openedMs(w: ReactionWindow): number | null {
  return w.openedAt
    ? Number(w.openedAt.seconds) * MS_PER_SECOND + Math.floor(w.openedAt.nanos / NANOS_PER_MS)
    : null;
}

/**
 * The seconds left before the window passes by itself (rounded up, never below 0 nor above the wait), or `null` for one with no
 * clock. 30 s from its turn; once its die (or its map, or its choice) is marked, one wait of 120 s from the later of the mark and the turn.
 */
export function waitSecondsLeft(w: ReactionWindow, mono = performance.now()): number | null {
  if (w.openedAt === undefined) {
    return null;
  }
  noteRead([w], mono);
  const since = Math.max(0, mono - (stamps.get(w) ?? mono));
  const openMs = Number(w.openMs);
  const marked = w.waitBeganAt !== undefined;
  const wait = marked ? ROLLING_WAIT_SECONDS : AUTO_PASS_SECONDS;
  const elapsed = (marked ? Math.min(Number(w.waitedMs), openMs) : openMs) + since;
  return Math.min(wait, Math.max(0, Math.ceil(wait - elapsed / MS_PER_SECOND)));
}

/** The window of an id as the combat last brought it, else the one given. */
export function latestWindow(e: Encounter | null | undefined, w: ReactionWindow): ReactionWindow {
  return e?.reactionWindows.find((x) => x.id === w.id) ?? w;
}
