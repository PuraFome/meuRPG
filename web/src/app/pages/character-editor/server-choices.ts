import { signal } from '@angular/core';

import type { ChoicesPreviewVm } from './character-editor.types';

/** How long the draft rests before the server is asked: a run of keystrokes (a favored enemy's race) asks once. */
const PAUSE_MS = 300;

/**
 * Whether two answers say the same: a signal set with an equal answer would still notify, and an effect that reads the
 * draft the answer feeds (the spell sections, the hit points) would ask again, for ever, with nothing changed.
 */
export function sameAnswer<T>(a: T | null, b: T): boolean {
  return a !== null && JSON.stringify(a) === JSON.stringify(b);
}

/**
 * The choices the server reads in the draft on screen (`PreviewChoices`, PM-05). The browser knows no rule: which
 * choices a race and a class ask, what each option stores and what is still open are the server's answer. Each
 * change of the draft asks once, after a pause; only the newest answer counts; while one is on the way the last
 * stays; a draft the server cannot read yet (no race or class) shows none; a call that fails keeps the last answer
 * (the save is still checked by the server, which refuses what is open).
 */
export class ServerChoices<T = ChoicesPreviewVm> {
  /** The newest answer, `null` while the draft has none to show. */
  readonly answer = signal<T | null>(null);

  /** Whether the newest answer was asked for the input of the answer before it (`true` for the first). */
  sameInput = true;

  private timer: ReturnType<typeof setTimeout> | null = null;
  private version = 0;
  private landedKey: string | null = null;

  /** `inputKey` says what the person entered, as text: it is read when each ask starts. */
  constructor(
    private readonly ask: () => Promise<T>,
    private readonly inputKey?: () => string,
  ) {}

  /** The draft changed. `ready` is false while it lacks what the server needs (a race and a class). */
  draftChanged(ready: boolean): void {
    const mine = ++this.version;
    this.clearTimer();
    if (!ready) {
      this.answer.set(null);
      return;
    }
    this.timer = setTimeout(() => {
      this.timer = null;
      const key = this.inputKey?.() ?? '';
      Promise.resolve()
        .then(() => this.ask())
        .then(
          (res) => {
            if (mine !== this.version) {
              return;
            }
            this.land(res, key);
          },
          () => {
            // Keeps the last answer: a blip must not take the step away from under the person.
          },
        );
    }, PAUSE_MS);
  }

  /**
   * The answer about the draft as it is now, asked at once (the pause is cut): what a save waits for. A draft that
   * changes while it travels is asked again. Rejects when the server does not answer.
   */
  async fresh(): Promise<T> {
    for (;;) {
      const mine = ++this.version;
      this.clearTimer();
      const key = this.inputKey?.() ?? '';
      const res = await this.ask();
      if (mine === this.version) {
        this.land(res, key);
        return res;
      }
    }
  }

  /** The page is gone: nothing more is asked, and no late answer lands. */
  stop(): void {
    this.version++;
    this.clearTimer();
    this.landedKey = null;
    this.answer.set(null);
  }

  private land(res: T, key: string): void {
    this.sameInput = this.landedKey === null || this.landedKey === key;
    this.landedKey = key;
    if (!sameAnswer(this.answer(), res)) {
      this.answer.set(res);
    }
  }

  private clearTimer(): void {
    if (this.timer !== null) {
      clearTimeout(this.timer);
      this.timer = null;
    }
  }
}
