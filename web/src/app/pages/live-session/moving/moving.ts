import {
  ElementRef,
  Injector,
  type Signal,
  afterNextRender,
  effect,
  signal,
  untracked,
} from '@angular/core';

import type { MapState } from '../../../core/maps/map-state';
import type { TokenMover } from '../../../core/maps/token-mover';
import { focusWithRing } from '../../../core/creatures/focus-ring';

/** What the view reads from the session page; each one is a signal of the page. */
export interface MovingInputs {
  /** Under 768 px: only a phone has the view. */
  readonly phone: Signal<boolean>;
  /** The session is live. */
  readonly live: Signal<boolean>;
  /** A fight is in the place of the board. */
  readonly combatOnScreen: Signal<boolean>;
  readonly currentMapId: Signal<string | null>;
  readonly shownImage: Signal<{ readonly id: string } | null>;
  readonly mapState: MapState;
  readonly mover: TokenMover;
}

/**
 * "Mover <nome>" on a phone: the view of the session page that takes the board's place (MR-012). It holds whether the view is
 * open, where its map opens, the image the master showed since then, and every way the view closes for good.
 */
export class Moving {
  readonly open = signal(false);
  /** The player's token when the view opened: the map opens there, once. */
  readonly spot = signal<{ readonly xBp: number; readonly yBp: number } | null>(null);
  private mapId: string | null = null;
  /** The image already on show, or already seen: it has no row. */
  private readonly seen = signal('');

  constructor(
    private readonly inputs: MovingInputs,
    private readonly host: ElementRef<HTMLElement>,
    private readonly injector: Injector,
  ) {
    effect(() => {
      if (inputs.shownImage() === null) {
        this.seen.set('');
      }
    });
    effect(() => {
      if (!this.open()) {
        return;
      }
      const narrow = inputs.phone();
      if (!narrow || this.over()) {
        untracked(() => this.leave(!narrow));
      }
    });
  }

  /** The image shown since the view opened and not seen yet. */
  imageNews(): boolean {
    const image = this.inputs.shownImage();
    return this.open() && image !== null && image.id !== this.seen();
  }

  /** The image was opened: its row goes. */
  imageSeen(): void {
    this.seen.set(this.inputs.shownImage()?.id ?? '');
  }

  /** "Mover <nome>" was pressed on a phone; the player's token is already chosen. */
  start(): void {
    const anchor = this.inputs.mover.anchor();
    if (!anchor) {
      return;
    }
    this.mapId = this.inputs.currentMapId();
    this.spot.set({ xBp: anchor.xBp, yBp: anchor.yBp });
    this.imageSeen();
    this.open.set(true);
  }

  /** "Voltar à sessão". */
  back(): void {
    this.leave(false);
  }

  /** The session, the fight, the map, the token or the master's switch took the view's reason away. */
  private over(): boolean {
    const { live, combatOnScreen, currentMapId, mapState, mover } = this.inputs;
    if (!live() || combatOnScreen() || currentMapId() !== this.mapId) {
      return true;
    }
    const status = mapState.status();
    if (status !== 'ready') {
      return status === 'gone' || status === 'idle';
    }
    return mapState.map()?.playersMoveTokens !== true || !mover.anchor();
  }

  /** `keep`: the choice stays for the card's panel (the screen grew past a phone). */
  private leave(keep: boolean): void {
    const { mover } = this.inputs;
    // A move on its way is still the player's own: the card says how it ended.
    if (mover.busy()) {
      mover.late.set(true);
    }
    if (!keep) {
      mover.selected.set([]);
      mover.target.set(null);
      mover.direction.set(null);
      if (!mover.busy()) {
        mover.drop();
      }
    }
    this.open.set(false);
    afterNextRender(
      () => focusBackFromMoving(this.host.nativeElement.querySelector('.player-board')),
      {
        injector: this.injector,
      },
    );
  }
}

/**
 * Focus after the view closes: "Mover <nome>"; with no button, the card's heading (the scene's "Mapa" tab has none: the line that
 * says who moves, or, with the token gone, the map's section). Something else that holds the focus by then, such as a sheet
 * that opened by itself, keeps it.
 */
export function focusBackFromMoving(board: HTMLElement | null): void {
  if (!board) {
    return;
  }
  const page = board.ownerDocument;
  const active = page.activeElement;
  if (
    (active !== null && active !== page.body && active.isConnected) ||
    page.querySelector('mat-dialog-container, mat-bottom-sheet-container') !== null
  ) {
    return;
  }
  const section = board.querySelector<HTMLElement>('section.map, section.map-row');
  const target =
    board.querySelector<HTMLElement>('app-player-move .pm__go') ??
    board.querySelector<HTMLElement>('#session-map-heading') ??
    board.querySelector<HTMLElement>('app-player-move .pm__line') ??
    section;
  if (section && target === section) {
    section.tabIndex = -1;
  }
  focusWithRing(target);
}
