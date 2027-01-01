import { DOCUMENT } from '@angular/common';
import { Injectable, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationCancel, NavigationEnd, NavigationError, Router } from '@angular/router';

const READ_MARK = 'readMark';

interface Mark {
  readonly campaign: string;
  /** Empty for a conversation with no line. */
  readonly line: string;
}

/**
 * The last line of the conversation read on this page, kept in this entry of `history.state`: it survives a reload,
 * a new tab starts without it, and nothing is sent. Read when the app starts and put back after each navigation,
 * because the router rewrites the state (see `ChunkReload`).
 */
@Injectable({ providedIn: 'root' })
export class ReadMark {
  private readonly history = inject(DOCUMENT).defaultView?.history;
  private mark: Mark | null = this.history?.state?.[READ_MARK] ?? null;

  constructor() {
    inject(Router)
      .events.pipe(takeUntilDestroyed())
      .subscribe((e) => {
        if (
          e instanceof NavigationEnd ||
          e instanceof NavigationCancel ||
          e instanceof NavigationError
        ) {
          this.put();
        }
      });
  }

  read(campaign: string): { line: string } | null {
    return this.mark?.campaign === campaign ? { line: this.mark.line } : null;
  }

  keep(campaign: string, last: { id: string } | undefined): void {
    const line = last?.id ?? '';
    if (this.mark?.campaign !== campaign || this.mark.line !== line) {
      this.mark = { campaign, line };
      this.put();
    }
  }

  private put(): void {
    if (this.mark) {
      this.history?.replaceState({ ...this.history.state, [READ_MARK]: this.mark }, '');
    }
  }
}
