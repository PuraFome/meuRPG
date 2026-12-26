import { computed, signal } from '@angular/core';
import { type Observable, defer, finalize } from 'rxjs';

/**
 * The one place that knows about the questions a player is asked, whatever opens them (reaction windows, opportunity
 * offers, contests): whether a question's sheet is on screen, and whether a question not opened yet waits. One question
 * is on screen at a time: a host opens nothing while `onScreen`, and a sheet with nothing left to ask closes when `waits`.
 */
export class QuestionQueue {
  private readonly held = signal(0);
  /** A question's sheet is on screen. */
  readonly onScreen = computed(() => this.held() > 0);

  private readonly hosts = new Map<string, () => boolean>();

  /** A host says whether a question of its own waits to be opened: one not opened yet, that it will open. */
  source(host: string, waits: () => boolean): void {
    this.hosts.set(host, waits);
  }

  /** A question of any host waits. It reads the hosts' signals, so an effect that asks follows them. */
  waits(): boolean {
    return [...this.hosts.values()].some((waits) => waits());
  }

  /** A question's sheet is on screen until the returned function runs. */
  take(): () => void {
    let taken = true;
    this.held.update((n) => n + 1);
    return () => {
      if (taken) {
        taken = false;
        this.held.update((n) => n - 1);
      }
    };
  }

  /** The sheet's stream, with the screen taken until it closes or fails. */
  hold<R>(sheet: Observable<R>): Observable<R> {
    return defer(() => sheet.pipe(finalize(this.take())));
  }
}
