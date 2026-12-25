import { afterRenderEffect, DestroyRef, Directive, ElementRef, inject, input } from '@angular/core';

/**
 * Keeps one block of the card with the open tab: it goes to the end of the panel named by the id, and back to where the
 * template wrote it when the id is `''`. The block is moved, never drawn again: what the master typed in it stays, and so
 * does what the page projected into it (a slot drawn in two places would lose its content).
 */
@Directive({ selector: '[appFollowTab]' })
export class FollowTab {
  readonly panelId = input.required<string>({ alias: 'appFollowTab' });

  constructor() {
    const block = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    let home: HTMLElement | null = null;
    let card: Element | null = null;
    // Angular removes what the template wrote, not a block that moved to another panel.
    inject(DestroyRef).onDestroy(() => block.remove());
    afterRenderEffect(() => {
      const id = this.panelId();
      home ??= block.parentElement;
      card ??= block.closest('section');
      const to = id ? card?.querySelector<HTMLElement>(`#${id}`) : home;
      if (to && block.parentElement !== to) {
        to.appendChild(block);
      }
    });
  }
}
