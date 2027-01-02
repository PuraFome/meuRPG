import { ElementRef, afterRenderEffect, inject } from '@angular/core';

/**
 * Where the focus goes when the button that was pressed leaves with the answer: to what `next` finds in its place. Only a
 * press made with the focus in the component (or in a menu of it) arms it, and a focus that has gone elsewhere meanwhile is
 * left there. It settles once the call is over, or once `state` changed with no call running.
 */
export class FocusAfter {
  private armed: { readonly state: string; busy: boolean } | null = null;

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  /** Built in the component's own injection context. */
  constructor(
    private readonly state: () => string,
    busy: () => boolean,
    next: (host: HTMLElement) => HTMLElement | null | undefined,
  ) {
    afterRenderEffect(() => {
      const now = this.state();
      const running = busy();
      const a = this.armed;
      if (!a) {
        return;
      }
      a.busy ||= running;
      if (running || (now === a.state && !a.busy)) {
        return;
      }
      this.armed = null;
      const on = document.activeElement;
      if (on === document.body || this.host.contains(on)) {
        next(this.host)?.focus();
      }
    });
  }

  arm(): void {
    const on = document.activeElement;
    if (this.host.contains(on) || on?.closest('.mat-mdc-menu-panel')) {
      this.armed = { state: this.state(), busy: false };
    }
  }
}
