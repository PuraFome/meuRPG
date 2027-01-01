import { DOCUMENT } from '@angular/common';
import {
  type Signal,
  type WritableSignal,
  DestroyRef,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  signal,
  untracked,
} from '@angular/core';

import { fullscreenOfHost } from '../../../core/ui/fullscreen';

/** What is not set aside behind a fight that covers the window: what opens or speaks over it. */
const OVER = '.cdk-overlay-container, .cdk-live-announcer-element, app-roll-overlay';
/** What takes Esc for itself while it is on screen. */
const TAKES_ESC =
  '.cdk-overlay-container [role="dialog"], .cdk-overlay-container [role="menu"], ' +
  '.cdk-overlay-container [role="listbox"], app-roll-overlay .scrim';

/**
 * The master's "Ver mapa": the host of the combat view in full screen, without the app's bar and the session's header. Where the
 * browser has no full screen for a page (an iPhone), the host covers the window by itself (`cover`): the rest of the page is inert
 * and does not scroll, and Esc leaves. While full the initiative order is folded; leaving puts the fold and the page's scroll back,
 * however the mode ended. Make it in an injection context.
 */
export class FullFight {
  private readonly doc = inject(DOCUMENT);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly browser = fullscreenOfHost();
  private readonly covering = signal(false);
  /** The host covers the window by itself. */
  readonly cover = this.covering.asReadonly();
  readonly full = computed(() =>
    this.browser.available ? this.browser.active() : this.covering(),
  );
  private scroll = 0;
  private before: { folded: boolean } | null = null;
  private uncover: (() => void) | null = null;

  constructor(
    private readonly allowed: Signal<boolean>,
    orderFolded: () => WritableSignal<boolean>,
  ) {
    const injector = inject(Injector);
    effect(() => {
      if (!allowed() && this.full()) {
        untracked(() => this.toggle());
      }
    });
    effect(() => {
      const full = this.full();
      untracked(() => {
        if (full && !this.before) {
          this.before = { folded: orderFolded()() };
          orderFolded().set(true);
          if (!this.browser.available) {
            this.uncover = this.setAside();
          }
        } else if (!full && this.before) {
          this.uncover?.();
          this.uncover = null;
          orderFolded().set(this.before.folded);
          this.before = null;
          const top = this.scroll;
          // The page has its height again only once it is drawn.
          afterNextRender(() => window.scrollTo(0, top), { injector });
        }
      });
    });
    inject(DestroyRef).onDestroy(() => this.uncover?.());
  }

  toggle(): void {
    if (!this.full()) {
      if (!this.allowed()) {
        return;
      }
      // Read before the browser takes the host out of the page's flow.
      this.scroll = window.scrollY;
    }
    if (this.browser.available) {
      this.browser.toggle();
    } else {
      this.covering.update((on) => !on);
    }
  }

  /** Sets the page behind aside and listens for Esc; returns what puts it all back. */
  private setAside(): () => void {
    const set: Element[] = [];
    for (
      let node = this.host;
      node !== this.doc.body && node.parentElement;
      node = node.parentElement
    ) {
      for (const other of Array.from(node.parentElement.children)) {
        if (other !== node && !other.matches(OVER) && !other.hasAttribute('inert')) {
          other.setAttribute('inert', '');
          set.push(other);
        }
      }
    }
    const root = this.doc.documentElement;
    const overflow = root.style.overflow;
    root.style.overflow = 'hidden';
    // A finger or a button held down is a drag in progress.
    let pressed = false;
    const press = (e: Event) => (pressed = e.type === 'pointerdown');
    const presses = ['pointerdown', 'pointerup', 'pointercancel'];
    const key = (e: KeyboardEvent) => {
      if (
        e.key === 'Escape' &&
        !e.defaultPrevented &&
        !pressed &&
        !this.doc.querySelector(TAKES_ESC)
      ) {
        this.toggle();
      }
    };
    presses.forEach((type) => this.doc.addEventListener(type, press, true));
    this.doc.addEventListener('keydown', key);
    return () => {
      set.forEach((el) => el.removeAttribute('inert'));
      root.style.overflow = overflow;
      presses.forEach((type) => this.doc.removeEventListener(type, press, true));
      this.doc.removeEventListener('keydown', key);
    };
  }
}
