import { signal } from '@angular/core';

import { LiveErrorKind, LiveEventVm } from './live-session.types';
import { routeEvent } from './live-stream-dispatch';
import type { LiveStreamHandlers } from './live-stream-handlers';

/**
 * Where the stream stands:
 * - `connecting`: the first connection, before `ready`;
 * - `live`: `ready` arrived and messages keep coming;
 * - `reconnecting`: it dropped and a new try is scheduled or running;
 * - `paused`: the tab is hidden, so the stream is closed on purpose and
 *   reopens when the tab is visible again (ADR-0005's cost guard);
 * - `closed`: over for good (the session ended, no access, signed out, or
 *   the page left).
 */
export type StreamStatus = 'connecting' | 'live' | 'reconnecting' | 'paused' | 'closed';

export type { LiveStreamHandlers } from './live-stream-handlers';

export interface LiveStreamOptions {
  open(signal: AbortSignal): AsyncIterable<LiveEventVm>;
  classify(err: unknown): LiveErrorKind;
  handlers: LiveStreamHandlers;
  document: Document;
  /** For tests; `Math.random` by default. */
  random?: () => number;
}

/** No message for this long (the server sends a heartbeat every 25 s):
 * the stream is dead, even if the connection looks open. */
export const DEAD_STREAM_MS = 60_000;
/** Hidden this long, the tab closes its stream. */
export const HIDDEN_CLOSE_MS = 2 * 60_000;
/** Backoff: 1 s, 2 s, 4 s … up to 30 s. */
export const BACKOFF_MAX_MS = 30_000;
/** A connection live this long, from its `ready`, puts the wait back to the shortest when it ends. */
export const STABLE_STREAM_MS = 60_000;
/** This many ends in a row with the server's "replaced" reason, and the page says so. */
export const REPLACED_IN_A_ROW = 2;

/** The wait before reconnection attempt `attempt` (0 first): doubling from
 * 1 s up to 30 s, each with ±20 % jitter so a table of phones doesn't
 * reconnect in lockstep after a server restart. */
export function backoffDelay(attempt: number, random: () => number = Math.random): number {
  const base = Math.min(BACKOFF_MAX_MS, 1000 * 2 ** attempt);
  return Math.min(BACKOFF_MAX_MS, Math.round(base * (0.8 + 0.4 * random())));
}

/**
 * The live session's stream, with ADR-0005's client rules
 * (docs/architecture/play/live-session.md#live-session):
 *
 * - `ready` first; the page reads the snapshot on each one;
 * - reconnects after any end that is not final, with backoff and jitter,
 *   and only while the tab is visible;
 * - the wait goes back to the shortest after a connection that was live for
 *   60 s from its `ready` (not at `ready` itself), and when a paused tab is
 *   visible again;
 * - two ends in a row because a newer stream replaced this one raise
 *   `replacedRepeatedly`; it still comes back by itself;
 * - closes itself after 2 minutes hidden, and reopens (with a new
 *   snapshot) when the tab is visible again;
 * - 60 seconds without any message is a dead stream: close and reconnect;
 * - `not_found` and `unauthenticated` end it without reconnecting;
 *   `NO_OPEN_SESSION` and `session_ended` end it as "the session ended".
 *
 * Plain TypeScript with signals, so its timing is tested with fake timers.
 */
export class LiveStream {
  readonly status = signal<StreamStatus>('connecting');
  /** When the last message (any, heartbeats too) arrived. */
  readonly lastMessageAt = signal<Date | null>(null);
  /** The last `REPLACED_IN_A_ROW` connections or more ended because a newer stream replaced them. */
  readonly replacedRepeatedly = signal(false);

  private readonly random: () => number;
  private controller: AbortController | null = null;
  private attempt = 0;
  private restarts = 0;
  /** When the connection now open said `ready`; `null` before that, and once it is over. */
  private readyAt: number | null = null;
  private replacements = 0;
  /** The session's hint number the page is up to date with: from `ready`, and after each re-read a heartbeat asked for. */
  private seenSeq = 0;
  private catchingUp = false;
  private retryTimer: ReturnType<typeof setTimeout> | null = null;
  private deadTimer: ReturnType<typeof setTimeout> | null = null;
  private hiddenTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly onVisibility = () => this.visibilityChanged();

  constructor(private readonly options: LiveStreamOptions) {
    this.random = options.random ?? Math.random;
  }

  start(): void {
    this.options.document.addEventListener('visibilitychange', this.onVisibility);
    if (this.hidden()) {
      // Opened in a background tab: wait until it is looked at.
      this.status.set('paused');
      return;
    }
    void this.connect();
  }

  /** Closes for good (the page is leaving, or the session is over). */
  stop(): void {
    this.status.set('closed');
    this.options.document.removeEventListener('visibilitychange', this.onVisibility);
    this.clearTimers();
    this.abortCurrent();
  }

  /** Drops the current stream and connects again after the backoff: the
   * page asks this when a snapshot failed, so the next `ready` reads a new
   * one. Each restart in a row waits longer, until the page says a snapshot
   * worked (`confirmHealthy`); the wait itself goes back to the shortest only
   * as after any other end. */
  restart(): void {
    if (this.status() === 'closed') {
      return;
    }
    this.restarts++;
    this.abortCurrent();
    this.attempt = Math.max(this.attempt, this.restarts);
    this.scheduleReconnect();
  }

  /** The page read a snapshot: the count of restarts in a row starts again. */
  confirmHealthy(): void {
    this.restarts = 0;
  }

  private async connect(): Promise<void> {
    this.clearRetry();
    if (this.status() === 'closed') {
      return;
    }
    if (this.hidden()) {
      this.status.set('paused');
      return;
    }
    const controller = new AbortController();
    this.controller = controller;
    // A re-read that began on the connection before this one no longer holds the new one back.
    this.catchingUp = false;
    this.armDeadTimer();
    try {
      for await (const event of this.options.open(controller.signal)) {
        if (controller !== this.controller) {
          return; // replaced: a newer connection owns the page now
        }
        this.lastMessageAt.set(new Date());
        this.armDeadTimer();
        if (this.receive(event) === 'over') {
          return;
        }
      }
      if (controller !== this.controller) {
        return;
      }
      // Ended without an error (the 10-minute cap, a server restart).
      this.controller = null;
      this.connectionOver(false);
      this.scheduleReconnect();
    } catch (err) {
      if (controller !== this.controller) {
        return; // we aborted it ourselves (dead stream, hidden tab, stop)
      }
      this.controller = null;
      this.failed(err);
    }
  }

  /** What one message does: `ready` makes the stream live and asks the page for a snapshot, `ended` closes it for good
   * (and the loop with it), anything else goes to the page's handler for its kind. */
  private receive(event: LiveEventVm): 'more' | 'over' {
    if (event.kind === 'ready') {
      this.readyAt = performance.now();
      this.status.set('live');
      this.seenSeq = event.sessionSeq ?? 0;
      this.options.handlers.onReady();
    } else if (event.kind === 'heartbeat') {
      this.heartbeat(event.sessionSeq);
    } else if (event.kind === 'ended') {
      this.stop();
      this.options.handlers.onEnded();
      return 'over';
    } else {
      routeEvent(this.options.handlers, event);
    }
    return 'more';
  }

  /** A heartbeat with a number ahead of `seenSeq` means a hint was lost (the per-event numbers are not compared: they are not in order):
   * the page reads again, once, and only a read that worked moves `seenSeq`. One that is equal or behind, or has no number, does nothing. */
  private heartbeat(sessionSeq: number | undefined): void {
    const behind = this.options.handlers.onBehind;
    if (sessionSeq === undefined || sessionSeq <= this.seenSeq || this.catchingUp || !behind) {
      return;
    }
    const controller = this.controller;
    this.catchingUp = true;
    void behind()
      .then(
        (ok) => ok,
        () => false,
      )
      .then((ok) => {
        // A newer connection set its own number from its own `ready`, and its own re-read state.
        if (controller !== this.controller) {
          return;
        }
        this.catchingUp = false;
        if (ok) {
          this.seenSeq = Math.max(this.seenSeq, sessionSeq);
        }
      });
  }

  /** The connection failed on its own: a fatal error ends the stream, the session being over too, and any other
   * error is tried again after the backoff. */
  private failed(err: unknown): void {
    const kind = this.options.classify(err);
    this.connectionOver(kind === 'replaced');
    switch (kind) {
      case 'no-access':
        this.stop();
        this.options.handlers.onFatal('no-access');
        return;
      case 'signed-out':
        this.stop();
        this.options.handlers.onFatal('signed-out');
        return;
      case 'no-session':
        this.stop();
        this.options.handlers.onEnded();
        return;
      default:
        this.scheduleReconnect();
    }
  }

  /** What the end of a connection leaves behind, whatever ended it: one that was live long enough puts the
   * wait back to the shortest. The count of replacements starts again after it, and after an end of any other kind. */
  private connectionOver(replaced: boolean): void {
    const stable = this.readyAt !== null && performance.now() - this.readyAt >= STABLE_STREAM_MS;
    this.readyAt = null;
    if (stable) {
      this.attempt = 0;
    }
    this.replacements = replaced ? (stable ? 1 : this.replacements + 1) : 0;
    this.replacedRepeatedly.set(this.replacements >= REPLACED_IN_A_ROW);
  }

  private scheduleReconnect(): void {
    this.clearDeadTimer();
    if (this.status() === 'closed') {
      return;
    }
    if (this.hidden()) {
      this.status.set('paused');
      return;
    }
    this.status.set('reconnecting');
    const delay = backoffDelay(this.attempt, this.random);
    this.attempt++;
    this.clearRetry();
    this.retryTimer = setTimeout(() => void this.connect(), delay);
  }

  private visibilityChanged(): void {
    if (this.status() === 'closed') {
      return;
    }
    if (this.hidden()) {
      // Keep the stream for 2 minutes (a quick look at another app), then
      // close it: a forgotten tab holds nothing open.
      this.clearHiddenTimer();
      this.hiddenTimer = setTimeout(() => {
        this.hiddenTimer = null;
        this.abortCurrent();
        this.clearRetry();
        this.clearDeadTimer();
        this.status.set('paused');
      }, HIDDEN_CLOSE_MS);
      return;
    }
    this.clearHiddenTimer();
    if (this.status() === 'paused') {
      // Back in view: connect now, not after a backoff.
      this.attempt = 0;
      this.status.set('reconnecting');
      void this.connect();
    }
  }

  private armDeadTimer(): void {
    this.clearDeadTimer();
    this.deadTimer = setTimeout(() => {
      this.deadTimer = null;
      this.abortCurrent();
      this.scheduleReconnect();
    }, DEAD_STREAM_MS);
  }

  private abortCurrent(): void {
    const controller = this.controller;
    this.controller = null;
    if (controller) {
      this.connectionOver(false);
      controller.abort();
    }
  }

  private hidden(): boolean {
    return this.options.document.visibilityState === 'hidden';
  }

  private clearTimers(): void {
    this.clearRetry();
    this.clearDeadTimer();
    this.clearHiddenTimer();
  }

  private clearRetry(): void {
    if (this.retryTimer !== null) {
      clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
  }

  private clearDeadTimer(): void {
    if (this.deadTimer !== null) {
      clearTimeout(this.deadTimer);
      this.deadTimer = null;
    }
  }

  private clearHiddenTimer(): void {
    if (this.hiddenTimer !== null) {
      clearTimeout(this.hiddenTimer);
      this.hiddenTimer = null;
    }
  }
}
