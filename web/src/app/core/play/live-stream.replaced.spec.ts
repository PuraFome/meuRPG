// The stream's wait after an end, and what it does when a newer stream of the same person replaces it: the real
// `LiveStream` against a fake hub that holds 4 streams and replaces the oldest, on a fake clock.
import { Code, ConnectError } from '@connectrpc/connect';

import {
  GameSessionBlockedReason,
  GameSessionBlockedSchema,
} from '../../../gen/meurpg/play/v1/play_pb';
import { classifyLiveError } from './live-error';
import { LiveErrorKind, LiveEventVm } from './live-session.types';
import { LiveStream, STABLE_STREAM_MS } from './live-stream';

/** The most streams of one person the server holds (`live.DefaultMaxPerUser`). */
const HUB_CAP = 4;
const HEARTBEAT_MS = 25_000;

class FailWith extends Error {
  constructor(readonly kind: LiveErrorKind) {
    super(kind);
  }
}

/** One connection: a queue the stream reads, ended by an error, by a clean end or by its own abort. */
class Connection {
  private readonly queue: (LiveEventVm | 'end' | Error)[] = [];
  private wake: (() => void) | null = null;

  push(item: LiveEventVm | 'end' | Error): void {
    this.queue.push(item);
    this.wake?.();
  }

  async *events(): AsyncIterable<LiveEventVm> {
    for (;;) {
      while (this.queue.length === 0) {
        await new Promise<void>((resolve) => (this.wake = resolve));
      }
      const next = this.queue.shift()!;
      if (next === 'end') {
        return;
      }
      if (next instanceof Error) {
        throw next;
      }
      yield next;
    }
  }
}

/** The server's side: it keeps the newest `HUB_CAP` connections and ends the oldest with "replaced". */
class Hub {
  private readonly held: { connection: Connection; page: Page | null }[] = [];

  open(connection: Connection, page: Page | null): void {
    this.held.push({ connection, page });
    if (this.held.length > HUB_CAP) {
      const oldest = this.held.shift()!;
      oldest.page?.replacedAt.push(Date.now());
      oldest.connection.push(new FailWith('replaced'));
    }
    connection.push({ kind: 'ready' });
  }

  drop(connection: Connection): void {
    const at = this.held.findIndex((h) => h.connection === connection);
    if (at >= 0) {
      this.held.splice(at, 1);
    }
  }

  /** A connection nobody reads any more, which the server was not told about. */
  openDead(): void {
    this.open(new Connection(), null);
  }

  heartbeat(): void {
    for (const h of this.held) {
      h.connection.push({ kind: 'heartbeat' });
    }
  }
}

/** One open page: the real stream, and when each connection was opened, said `ready` and was replaced. */
class Page {
  readonly openedAt: number[] = [];
  readonly readyAt: number[] = [];
  readonly replacedAt: number[] = [];
  latest = new Connection();
  readonly stream: LiveStream;

  constructor(hub: Hub | null) {
    this.stream = new LiveStream({
      open: (signal) => {
        const connection = new Connection();
        this.latest = connection;
        this.openedAt.push(Date.now());
        signal.addEventListener('abort', () => {
          hub?.drop(connection);
          connection.push(new Error('aborted'));
        });
        hub?.open(connection, this);
        return connection.events();
      },
      classify: (err) => (err instanceof FailWith ? err.kind : 'transient'),
      handlers: {
        onReady: () => this.readyAt.push(Date.now()),
        onVitals: vi.fn(),
        onEnded: vi.fn(),
        onFatal: vi.fn(),
      },
      document,
      random: () => 0.5,
    });
  }
}

function setVisibility(state: 'visible' | 'hidden'): void {
  Object.defineProperty(document, 'visibilityState', { value: state, configurable: true });
  document.dispatchEvent(new Event('visibilitychange'));
}

describe('LiveStream and the streams of one person', () => {
  let hub: Hub;
  let pages: Page[];
  let beat: ReturnType<typeof setInterval>;
  const flush = () => vi.advanceTimersByTimeAsync(0);
  const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);

  beforeEach(() => {
    vi.useFakeTimers();
    setVisibility('visible');
    hub = new Hub();
    pages = [];
    beat = setInterval(() => hub.heartbeat(), HEARTBEAT_MS);
  });

  afterEach(() => {
    pages.forEach((p) => p.stream.stop());
    clearInterval(beat);
    vi.useRealTimers();
    setVisibility('visible');
  });

  async function openPage(on: Hub | null = hub): Promise<Page> {
    const page = new Page(on);
    pages.push(page);
    page.stream.start();
    await flush();
    return page;
  }

  it('brings every one of five open pages back by itself, without hammering the server', async () => {
    for (let i = 0; i < 5; i++) {
      await openPage();
    }
    await wait(10 * 60_000);

    const connections = pages.reduce((sum, p) => sum + p.openedAt.length, 0);
    expect(connections).toBeLessThanOrEqual(80);
    for (const page of pages) {
      // A replacement in the last 31 s of the run may still be waiting its turn.
      const due = page.replacedAt.filter((at) => at < Date.now() - 31_000);
      expect(due.length).toBeGreaterThan(0);
      for (const at of due) {
        expect(page.readyAt.some((ready) => ready > at && ready - at <= 30_000)).toBe(true);
      }
    }
  });

  it('leaves one open page live after it takes the place of a dead stream', async () => {
    const page = await openPage();
    for (let i = 0; i < HUB_CAP; i++) {
      hub.openDead();
    }
    await wait(10 * 60_000);

    expect(page.openedAt.length).toBeLessThanOrEqual(2);
    expect(page.stream.status()).toBe('live');
    expect(page.stream.replacedRepeatedly()).toBe(false);
  });

  /** A page on no hub, its waits already up to 4 s after two failed tries. */
  async function afterTwoFailures(): Promise<Page> {
    const page = await openPage(null);
    for (const ms of [1000, 2000]) {
      page.latest.push(new Error('network'));
      await wait(ms);
    }
    page.latest.push({ kind: 'ready' });
    await flush();
    return page;
  }

  /** How long the page waits before it connects again, after `end` is pushed. */
  async function waitAfter(page: Page, end: 'end' | Error): Promise<number> {
    const before = page.openedAt.length;
    const at = Date.now();
    page.latest.push(end);
    await flush();
    while (page.openedAt.length === before) {
      await wait(500);
    }
    return page.openedAt.at(-1)! - at;
  }

  /** `ms` of a connection the server keeps alive. */
  async function live(page: Page, ms: number): Promise<void> {
    for (let left = ms; left > 0; left -= HEARTBEAT_MS) {
      await wait(Math.min(HEARTBEAT_MS, left));
      page.latest.push({ kind: 'heartbeat' });
    }
    await flush();
  }

  it.each<[string, number, number]>([
    ['keeps the longer wait after 59 s', STABLE_STREAM_MS - 1_000, 4_000],
    ['waits the shortest after 60 s', STABLE_STREAM_MS, 1_000],
  ])('%s from `ready`', async (_name, lived, expected) => {
    const page = await afterTwoFailures();
    await live(page, lived);
    expect(await waitAfter(page, new Error('network'))).toBe(expected);
  });

  /** The page's current connection is replaced (or ends otherwise), and the next one is ready. */
  async function endThenReady(page: Page, end: 'end' | Error): Promise<void> {
    await waitAfter(page, end);
    page.latest.push({ kind: 'ready' });
    await flush();
  }

  const replaced = () => new FailWith('replaced');

  it('says it keeps being replaced after two replacements in a row, not after one', async () => {
    const page = await openPage(null);
    page.latest.push({ kind: 'ready' });
    await endThenReady(page, replaced());
    expect(page.stream.replacedRepeatedly()).toBe(false);
    await endThenReady(page, replaced());
    expect(page.stream.replacedRepeatedly()).toBe(true);
  });

  it.each<[string, () => 'end' | Error]>([
    ['a clean end', () => 'end'],
    ['a network error', () => new Error('network')],
  ])('starts the count again at %s', async (_name, other) => {
    const page = await openPage(null);
    page.latest.push({ kind: 'ready' });
    await endThenReady(page, replaced());
    await endThenReady(page, other());
    await endThenReady(page, replaced());
    expect(page.stream.replacedRepeatedly()).toBe(false);
  });

  it('starts the count again after a connection that lived 60 s', async () => {
    const page = await openPage(null);
    page.latest.push({ kind: 'ready' });
    await endThenReady(page, replaced());
    await endThenReady(page, replaced());
    await live(page, STABLE_STREAM_MS);
    await endThenReady(page, replaced());
    expect(page.stream.replacedRepeatedly()).toBe(false);
  });

  it('connects again 1 s after the server ends a long-lived stream', async () => {
    const page = await afterTwoFailures();
    await live(page, 10 * 60_000);
    expect(await waitAfter(page, 'end')).toBe(1_000);
  });

  it('connects at once when the tab comes back to view', async () => {
    const page = await afterTwoFailures();
    setVisibility('hidden');
    page.latest.push(new Error('network'));
    await flush();
    expect(page.stream.status()).toBe('paused');
    const before = page.openedAt.length;
    setVisibility('visible');
    await flush();
    expect(page.openedAt.length).toBe(before + 1);
  });

  it('connects again 1 s after a stream that had gone quiet for 60 s', async () => {
    const page = await afterTwoFailures();
    const before = page.openedAt.length;
    await wait(STABLE_STREAM_MS);
    expect(page.stream.status()).toBe('reconnecting');
    await wait(1_000);
    expect(page.openedAt.length).toBe(before + 1);
  });
});

describe('classifyLiveError and a replaced stream', () => {
  const unavailable = (reason: GameSessionBlockedReason) =>
    new ConnectError('x', Code.Unavailable, undefined, [
      { desc: GameSessionBlockedSchema, value: { reason } },
    ]);

  it('reads it from the detail', () => {
    expect(classifyLiveError(unavailable(GameSessionBlockedReason.STREAM_REPLACED))).toBe(
      'replaced',
    );
  });

  it('keeps any other `unavailable` transient, whatever its message says', () => {
    expect(classifyLiveError(new ConnectError('replaced', Code.Unavailable))).toBe('transient');
  });
});
