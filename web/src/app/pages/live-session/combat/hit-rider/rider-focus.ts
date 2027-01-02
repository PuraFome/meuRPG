/** Where the focus goes when the button that had it is gone, the first of these that takes it: never the page itself. */
const TARGETS = [
  '[data-testid="rider-note"]',
  '[data-testid="turn-note"]',
  '[data-testid="hit-rider"] button:not([disabled])',
  '#groups-title',
  'h1, h2',
];

export function focusAfterRider(doc: Document): void {
  for (const selector of TARGETS) {
    const el = doc.querySelector<HTMLElement>(selector);
    if (el) {
      if (el.tagName !== 'BUTTON') {
        el.tabIndex = -1;
      }
      el.focus();
      if (doc.activeElement === el) {
        return;
      }
    }
  }
}

/** Brings the first offer's card of a player's page into view, with the focus on its first button. */
export function focusRider(doc: Document): void {
  const card = doc.querySelector('app-combat-player-turn [data-testid="hit-rider"]');
  card?.scrollIntoView?.({ block: 'nearest' });
  card?.querySelector<HTMLElement>('button:not([disabled])')?.focus({ preventScroll: true });
}

/** Whether the focus fell to the page. */
export const focusLost = (doc: Document) => !doc.activeElement || doc.activeElement === doc.body;

/**
 * Keeps the focus of the cards off the page: a card that leaves, or a button that was off while the server answered,
 * would drop it there.
 */
export class RiderFocus {
  /** What had the focus inside the cards, until it goes elsewhere. */
  private held: HTMLButtonElement | null = null;

  constructor(
    private readonly host: HTMLElement,
    private readonly doc: Document,
  ) {}

  entered(event: FocusEvent): void {
    this.held = event.target as HTMLButtonElement;
  }

  left(event: FocusEvent): void {
    if (event.relatedTarget && !this.host.contains(event.relatedTarget as Node)) {
      this.held = null;
    }
  }

  /** The focus of the button just pressed is sent on by whoever pressed it. */
  release(): void {
    this.held = null;
  }

  /** After a render with no answer on its way. */
  keep(): void {
    const was = this.held;
    if (!was || !focusLost(this.doc)) {
      return;
    }
    if (was.isConnected && !was.disabled) {
      was.focus();
    } else {
      this.held = null;
      focusAfterRider(this.doc);
    }
  }
}
