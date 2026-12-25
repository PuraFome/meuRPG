/**
 * What an open sheet reads again while the fight goes on: one read at a time, and a revision that arrives during a read is
 * read after it, so the last one wins. A failed read, or an answer `keep` refuses, leaves what is there.
 */

import { type Signal, signal } from '@angular/core';

export class RevisionRead<T> {
  private readonly last = signal<T | null>(null);
  /** The last answer kept, or `null` before the first one. */
  readonly value: Signal<T | null> = this.last.asReadonly();
  private wanted = 0;
  private done = 0;
  private reading = false;

  constructor(
    private readonly ask: () => Promise<T>,
    private readonly keep: (answer: T) => boolean = () => true,
  ) {}

  /** The revision already on the screen: it is not read again. */
  seen(revision: number): void {
    this.done = Math.max(this.done, revision);
  }

  /** A newer read took over: what was kept is older than it. */
  forget(): void {
    this.last.set(null);
  }

  async at(revision: number): Promise<void> {
    this.wanted = Math.max(this.wanted, revision);
    if (this.reading) {
      return;
    }
    this.reading = true;
    while (this.wanted > this.done) {
      this.done = this.wanted;
      try {
        const answer = await this.ask();
        // An answer already out of date is dropped: the loop asks for the newer one.
        if (this.done === this.wanted && this.keep(answer)) {
          this.last.set(answer);
        }
      } catch {
        // The next change of the fight asks again.
      }
    }
    this.reading = false;
  }
}
