import {
  DestroyRef,
  ElementRef,
  afterRenderEffect,
  inject,
  signal,
  untracked,
} from '@angular/core';

import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { jointTurn } from '../../../../core/combat/joint-turn';
import { keepClear } from '../../../../shared/scroll-clearance/scroll-clearance';

/** The room left between the held row and what takes the focus beside it, in px. */
const GAP = 16;
/** What a held row closes: the opened part, the commanded rows under it and the rows of a shared turn. */
const CLOSABLE = '.row__open, .row--under, .rows, app-row-held';
const HELD = ['mo-held', 'mo-held--top', 'mo-held--bottom'];

type View = Pick<DOMRect, 'top' | 'bottom'>;

/** What a question of the list, a menu of it or a cover being marked look like. */
const ASKING = '[aria-haspopup][aria-expanded="true"], [role="alertdialog"], app-cover-mark';

/**
 * The row of the turn (#1906), for the order of the master and its folded strip. When the turn passes, the list scrolls by
 * itself until that row has one row above it; the page never moves, and neither does the list while the reader is using it.
 * Scrolled away, the same row (the `.mo-turn` item) sticks at the edge it would leave by, closed (`mo-held`). Where the
 * list is as tall as its rows and the page scrolls (a phone), the edges are the app's bar and the turn's bar.
 */
export class TurnRow {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private followed: string | null = null;
  private list: HTMLElement | null = null;
  private pointer = false;
  private readonly heldTop = signal<HTMLElement | undefined>(undefined);
  private readonly heldBottom = signal<HTMLElement | undefined>(undefined);

  private observer: ResizeObserver | null = null;

  /**
   * Built in the list's own injection context: the host is the list. `layout` reads what changes the rows, and `measured`
   * is told each time the held row is placed again.
   */
  constructor(
    private readonly encounter: () => Encounter,
    layout: () => unknown,
    private readonly measured: () => void,
  ) {
    keepClear(() => this.heldTop(), 'top');
    keepClear(() => this.heldBottom(), 'bottom');
    this.listen(inject(DestroyRef));
    afterRenderEffect(() => {
      this.turn();
      layout();
      untracked(() => this.update());
    });
  }

  private listen(destroy: DestroyRef): void {
    const hold = () => this.hold();
    const later = () => queueMicrotask(hold);
    const down = () => (this.pointer = true);
    const up = () => (this.pointer = false);
    const press = (e: Event) => this.press(e);
    this.observer =
      typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => this.update());
    this.host.addEventListener('scroll', hold, true);
    this.host.addEventListener('focusin', later);
    this.host.addEventListener('focusout', later);
    this.host.addEventListener('pointerdown', down);
    this.host.addEventListener('click', press, true);
    window.addEventListener('pointerup', up);
    window.addEventListener('pointercancel', up);
    window.addEventListener('scroll', hold, { passive: true });
    window.addEventListener('resize', hold);
    destroy.onDestroy(() => {
      this.observer?.disconnect();
      window.removeEventListener('pointerup', up);
      window.removeEventListener('pointercancel', up);
      window.removeEventListener('scroll', hold);
      window.removeEventListener('resize', hold);
    });
  }

  /** Changes when the turn does; a shared turn is one, whichever of its members the server names. */
  private turn(): string {
    const e = this.encounter();
    const joint = jointTurn(e);
    return `${e.round}:${joint ? `joint ${joint.members[0].initiative}` : e.currentCombatantId}`;
  }

  private update(): void {
    const turn = this.turn();
    const list = this.host.querySelector<HTMLElement>('.order__scroll, .strip__list');
    if (list !== this.list) {
      // A list drawn anew (folded or opened) is placed as on its first draw.
      this.list = list;
      this.followed = null;
      this.observer?.disconnect();
      if (list) {
        this.observer?.observe(list);
      }
    }
    this.release();
    if (list && turn !== this.followed && this.follow(list)) {
      this.followed = turn;
    }
    this.hold();
  }

  /** Whether this turn is dealt with: false while the list is not on screen yet. */
  private follow(list: HTMLElement): boolean {
    if (!list.clientHeight) {
      return false;
    }
    const item = list.querySelector<HTMLElement>('.mo-turn');
    if (!item) {
      return false;
    }
    if (!pageScrolls(list) && !this.inUse()) {
      const behavior = this.followed === null ? 'auto' : glide();
      list.scrollTo({ top: placeOf(list, item), behavior });
    }
    return true;
  }

  private inUse(): boolean {
    return (
      this.pointer ||
      this.host.contains(document.activeElement) ||
      !!this.host.querySelector(ASKING)
    );
  }

  private release(): void {
    for (const held of this.host.querySelectorAll<HTMLElement>('.mo-held')) {
      held.classList.remove(...HELD);
      Object.assign(held.style, { top: '', bottom: '', marginBottom: '' });
    }
    if (this.list) {
      Object.assign(this.list.style, { scrollPaddingTop: '', scrollPaddingBottom: '' });
    }
  }

  /** Lays the turn's row out as it is, and sticks it at an edge when it would leave by it. */
  private hold(): void {
    this.release();
    const list = this.list;
    const item = list?.querySelector<HTMLElement>('.mo-turn');
    const held = list && item && this.mayHold(list, item) ? this.stick(list, item) : null;
    const page = !!list && pageScrolls(list);
    this.heldTop.set(page && held === 'top' ? item! : undefined);
    this.heldBottom.set(page && held === 'bottom' ? item! : undefined);
    this.measured();
  }

  private mayHold(list: HTMLElement, item: HTMLElement): boolean {
    const scrolls = pageScrolls(list) || list.scrollHeight > list.clientHeight + 1;
    // Holding would close what has the focus or a question.
    const closed = document.activeElement?.closest(CLOSABLE);
    return (
      scrolls && !(closed && item.contains(closed)) && !item.querySelector('[role="alertdialog"]')
    );
  }

  private stick(list: HTMLElement, item: HTMLElement): 'top' | 'bottom' | null {
    const view = viewOf(list);
    const box = item.getBoundingClientRect();
    if (!box.height) {
      return null;
    }
    item.classList.add('mo-held');
    const closed = item.offsetHeight;
    // Open, it gives way until only the height of its first line is left; at the foot, as soon as that no longer fits.
    const edge =
      box.bottom - closed < view.top ? 'top' : box.top + closed > view.bottom ? 'bottom' : null;
    if (!edge) {
      item.classList.remove('mo-held');
      return null;
    }
    item.classList.add(`mo-held--${edge}`);
    // What closed keeps its room in the list, so nothing under the finger jumps.
    const margin = parseFloat(getComputedStyle(item).marginBottom) || 0;
    item.style.marginBottom = `${margin + Math.max(0, box.height - closed)}px`;
    if (pageScrolls(list)) {
      item.style.top = `${view.top}px`;
      item.style.bottom = `${window.innerHeight - view.bottom}px`;
    } else {
      const { paddingTop, paddingBottom } = getComputedStyle(list);
      item.style.top = `${-(parseFloat(paddingTop) || 0)}px`;
      item.style.bottom = `${-(parseFloat(paddingBottom) || 0)}px`;
      const side = edge === 'top' ? 'scrollPaddingTop' : 'scrollPaddingBottom';
      list.style[side] = `${closed + GAP}px`;
    }
    return edge;
  }

  /** A press on the held row takes the reader to its place; there it opens, and an open one stays open. */
  private press(event: Event): void {
    const target = event.target as Element;
    const held = target.closest<HTMLElement>('.mo-held');
    const list = this.list;
    if (!held || !list) {
      return;
    }
    this.release();
    if (pageScrolls(list)) {
      const above = rowAbove(list, held) ?? held;
      window.scrollBy({
        top: above.getBoundingClientRect().top - viewOf(list).top,
        behavior: glide(),
      });
    } else {
      list.scrollTo({ top: placeOf(list, held), behavior: glide() });
    }
    if (target.closest('.row__head[aria-expanded="true"]')) {
      event.stopPropagation();
    }
  }
}

const pageScrolls = (list: HTMLElement) => getComputedStyle(list).overflowY === 'visible';

const glide = (): ScrollBehavior =>
  typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches
    ? 'auto'
    : 'smooth';

function viewOf(list: HTMLElement): View {
  if (!pageScrolls(list)) {
    return list.getBoundingClientRect();
  }
  const appBar = document.querySelector('.app-bar');
  const turnBar = document.querySelector('.phone__bar');
  return {
    top: appBar?.getBoundingClientRect().bottom ?? 0,
    bottom: turnBar?.getBoundingClientRect().top ?? window.innerHeight,
  };
}

/** The row over the turn's: the last one of the box before it, in a shared turn's order. */
function rowAbove(list: HTMLElement, item: HTMLElement): Element | undefined {
  const rows = Array.from(
    list.matches('.strip__list') ? list.children : list.querySelectorAll('li.row'),
  );
  return rows[rows.findIndex((row) => item === row || item.contains(row)) - 1];
}

/** The list's scroll that leaves one row above the turn's, or as near as its ends and the row's own height let it. */
function placeOf(list: HTMLElement, item: HTMLElement): number {
  const from = list.getBoundingClientRect().top - list.scrollTop;
  const pad = parseFloat(getComputedStyle(list).paddingTop) || 0;
  const box = item.getBoundingClientRect();
  const top = box.top - from;
  const above = rowAbove(list, item);
  let place = above ? above.getBoundingClientRect().top - from - pad : 0;
  if (top + box.height - place > list.clientHeight) {
    place = Math.min(top, top + box.height - list.clientHeight);
  }
  return Math.max(0, Math.min(place, list.scrollHeight - list.clientHeight));
}
