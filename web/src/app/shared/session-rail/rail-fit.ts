import { DOCUMENT } from '@angular/common';
import { DestroyRef, ElementRef, afterNextRender, inject } from '@angular/core';

/** The room the stylesheet already leaves under the rail. */
const TAIL = 48;

/**
 * The rail is as tall as the room under its sticky top, but before the page scrolls to where it sticks it starts lower (under the
 * bars of the page, or under a card whose height no stylesheet knows). `--mr-rail-tail` is set to that difference when it is more than
 * the room already left, so the rail's end, with the box to write in, stays inside the window. Call it in a constructor.
 */
export function keepRailInWindow(): void {
  const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  const document = inject(DOCUMENT);
  const destroyRef = inject(DestroyRef);
  const window = document.defaultView!;
  const fit = () => {
    const over = Math.round(
      host.getBoundingClientRect().top - parseFloat(window.getComputedStyle(host).top),
    );
    if (over > TAIL) {
      host.style.setProperty('--mr-rail-tail', `${over}px`);
    } else {
      host.style.removeProperty('--mr-rail-tail');
    }
  };
  afterNextRender(() => {
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(fit);
    observer?.observe(document.body);
    window.addEventListener('scroll', fit, { capture: true, passive: true });
    window.addEventListener('resize', fit);
    fit();
    destroyRef.onDestroy(() => {
      observer?.disconnect();
      window.removeEventListener('scroll', fit, { capture: true });
      window.removeEventListener('resize', fit);
    });
  });
}
