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
const CLOSABLE = '.row__open, .row--under, .rows';
const HELD = ['mo-held', 'mo-held--top', 'mo-held--bottom'];

/** Who was on turn, and in which round. */
interface Turn {
  readonly round: number;
  readonly ids: readonly string[];
}

/** What a question of the list, a menu of it or a cover being marked look like. */
const ASKING = '[aria-haspopup][aria-expanded="true"], [role="alertdialog"], app-cover-mark';

/**
 * The row of the turn (#1906), of the master's order and its strip: a new turn scrolls the list (never the page) to one row
 * above it, unless it is in use; scrolled away, that `.mo-turn` item sticks closed (`mo-held`) at the edge it left by.
 */
export class TurnRow {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private followed: Turn | null = null;
  private list: HTMLElement | null = null;
  /** A token of the strip was pressed: the list to be drawn shows the row that opened. */
  private opened = false;
  /** The heads of the held row that were open, said closed until it is let go. */
  private shut: Element[] = [];
  /** What a held row put its scroll padding on. */
  private padded: HTMLElement | null = null;
  /** The item whose margin keeps the room of what a held row closes. */
  private roomed: HTMLElement | null = null;
  private readonly heldTop = signal<HTMLElement | undefined>(undefined);
  private readonly heldBottom = signal<HTMLElement | undefined>(undefined);
  private observer: ResizeObserver | null = null;

  /** Built in the list's injection context. `layout` reads what changes the rows; `measured` hears each new placing. */
  constructor(
    private readonly encounter: () => Encounter,
    layout: () => unknown,
    private readonly measured: () => void,
  ) {
    keepClear(() => this.heldTop(), 'top');
    keepClear(() => this.heldBottom(), 'bottom');
    this.listen(inject(DestroyRef));
    afterRenderEffect(() => {
      const turn = this.turn();
      layout();
      untracked(() => this.update(turn));
    });
  }

  private listen(destroy: DestroyRef): void {
    const hold = () => this.hold();
    const later = () => queueMicrotask(hold);
    const press = (e: Event) => this.press(e);
    this.observer =
      typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => this.update());
    this.host.addEventListener('focusout', later);
    this.host.addEventListener('click', press, true);
    // Every scroll is heard: the list's, the page's and that of whatever else holds the list.
    document.addEventListener('scroll', hold, { capture: true, passive: true });
    window.addEventListener('resize', hold);
    destroy.onDestroy(() => {
      this.observer?.disconnect();
      document.removeEventListener('scroll', hold, true);
      window.removeEventListener('resize', hold);
    });
  }

  private turn(): Turn {
    const e = this.encounter();
    const ids = jointTurn(e)?.members.map((m) => m.id);
    return { round: e.round, ids: ids ?? [e.currentCombatantId] };
  }

  private update(turn = this.turn()): void {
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
    if (list && (sameTurn(this.followed, turn) || this.follow(list))) {
      this.followed = turn;
    }
    this.hold();
  }

  /** Whether this turn is dealt with: false while the list is not on screen yet. */
  private follow(list: HTMLElement): boolean {
    const wanted = this.opened ? '.row--open' : '.mo-turn';
    const item = list.clientHeight ? list.querySelector<HTMLElement>(wanted) : null;
    if (!item) {
      return false;
    }
    if (listScrolls(list) && !this.inUse()) {
      const behavior = this.followed === null ? 'auto' : glide();
      list.scrollTo({ top: placeOf(list, item), behavior });
    }
    this.opened = false;
    return true;
  }

  private inUse(): boolean {
    // A list drawn anew has no place to be pulled from, so the pointer over it does not count then.
    return (
      (this.followed !== null && this.host.matches(':hover')) ||
      this.host.contains(document.activeElement) ||
      !!this.host.querySelector(ASKING)
    );
  }

  private release(): void {
    this.shut.splice(0).forEach((head) => head.setAttribute('aria-expanded', 'true'));
    for (const held of this.host.querySelectorAll<HTMLElement>('.mo-held')) {
      held.classList.remove(...HELD);
      Object.assign(held.style, { top: '', bottom: '' });
    }
    Object.assign(this.roomed?.style ?? {}, { marginTop: '', marginBottom: '' });
    Object.assign(this.padded?.style ?? {}, { scrollPaddingTop: '', scrollPaddingBottom: '' });
  }

  /** Lays the turn's row out as it is, and sticks it at an edge when it would leave by it. */
  private hold(): void {
    this.release();
    const list = this.list;
    const item = list?.querySelector<HTMLElement>('.mo-turn');
    const held = list && item && this.mayHold(item) ? this.stick(list, item) : null;
    const page = !!list && !scrollerOf(list);
    this.heldTop.set(page && held === 'top' ? item! : undefined);
    this.heldBottom.set(page && held === 'bottom' ? item! : undefined);
    this.measured();
  }

  private mayHold(item: HTMLElement): boolean {
    // Holding would close what has the focus or a question.
    const closed = document.activeElement?.closest(CLOSABLE);
    return !(closed && item.contains(closed)) && !item.querySelector(ASKING);
  }

  private stick(list: HTMLElement, item: HTMLElement): 'top' | 'bottom' | null {
    const scroller = scrollerOf(list);
    const view = viewOf(scroller);
    const box = item.getBoundingClientRect();
    if (!box.height) {
      return null;
    }
    // What closes keeps its room in the list, before it closes too: a list cut short for a moment would lose its place.
    // The room is the next item's: a held row does not come nearer to the list's end than its own margin.
    this.roomed = (item.nextElementSibling as HTMLElement | null) ?? item;
    const side = this.roomed === item ? 'marginBottom' : 'marginTop';
    const margin = parseFloat(getComputedStyle(this.roomed)[side]) || 0;
    this.roomed.style[side] = `${margin + box.height}px`;
    item.classList.add('mo-held');
    const closed = item.offsetHeight;
    // Open, it gives way until only the height of its first line is left; at the foot, as soon as that no longer fits.
    const edge =
      box.bottom - closed < view.top ? 'top' : box.top + closed > view.bottom ? 'bottom' : null;
    if (!edge) {
      item.classList.remove('mo-held');
      this.roomed.style[side] = '';
      return null;
    }
    item.classList.add(`mo-held--${edge}`);
    this.shut = Array.from(item.querySelectorAll('.row__head[aria-expanded="true"]'));
    this.shut.forEach((head) => head.setAttribute('aria-expanded', 'false'));
    this.roomed.style[side] = `${margin + Math.max(0, box.height - closed)}px`;
    this.padded = pin(item, scroller, view, edge, closed);
    return edge;
  }

  /** A press on the held row takes the reader to its place; there it opens, and an open one stays open. */
  private press(event: Event): void {
    const target = event.target as Element;
    this.opened ||= !!target.closest('.strip__token');
    const held = target.closest<HTMLElement>('.mo-held');
    const list = this.list;
    if (!held || !list) {
      return;
    }
    this.release();
    if (listScrolls(list)) {
      list.scrollTo({ top: placeOf(list, held), behavior: glide() });
    } else {
      const scroller = scrollerOf(list);
      const above = (rowAbove(list, held) ?? held).getBoundingClientRect();
      (scroller ?? window).scrollBy({ top: above.top - viewOf(scroller).top, behavior: glide() });
    }
    if (target.closest('.row__head[aria-expanded="true"]')) {
      event.stopPropagation();
    }
  }
}

/** Sticks the held row at the edge of the view, and gives what scrolls it the room beside it: what was padded, if any. */
function pin(
  item: HTMLElement,
  scroller: HTMLElement | null,
  view: Pick<DOMRect, 'top' | 'bottom'>,
  edge: 'top' | 'bottom',
  closed: number,
): HTMLElement | null {
  // A sticky row's edges are those of what scrolls it, less its padding; the window's, where the page scrolls.
  const frame = scroller?.getBoundingClientRect() ?? { top: 0, bottom: window.innerHeight };
  const style = scroller && getComputedStyle(scroller);
  const over = view.top - frame.top;
  const under = frame.bottom - view.bottom;
  item.style.top = `${over - (parseFloat(style?.paddingTop ?? '') || 0)}px`;
  item.style.bottom = `${under - (parseFloat(style?.paddingBottom ?? '') || 0)}px`;
  if (scroller) {
    const inset = edge === 'top' ? 'scrollPaddingTop' : 'scrollPaddingBottom';
    scroller.style[inset] = `${closed + GAP + (edge === 'top' ? over : under)}px`;
  }
  return scroller;
}

const listScrolls = (list: HTMLElement) => getComputedStyle(list).overflowY !== 'visible';

/** What scrolls the list: the list itself, else its nearest ancestor that does (the rail's panels), else `null`, the page. */
function scrollerOf(list: HTMLElement): HTMLElement | null {
  let e: HTMLElement | null = list;
  if (!listScrolls(list)) {
    do {
      e = e.parentElement;
    } while (e && e !== document.body && !/auto|scroll|hidden/.test(getComputedStyle(e).overflowY));
  }
  return e === document.body ? null : e;
}

const sameTurn = (was: Turn | null, now: Turn) =>
  was?.round === now.round && now.ids.some((id) => was.ids.includes(id));

const glide = (): ScrollBehavior =>
  globalThis.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth';

/** What is seen of the list: the box of what scrolls it (the window, for the page), cut to the window and the app's bars. */
function viewOf(scroller: HTMLElement | null): Pick<DOMRect, 'top' | 'bottom'> {
  const bar = (name: string) => document.querySelector(name)?.getBoundingClientRect();
  const box = scroller?.getBoundingClientRect();
  return {
    top: Math.max(box?.top ?? 0, bar('.app-bar')?.bottom ?? 0),
    // With the page at its top a column ends under the window's edge.
    bottom: Math.min(
      box?.bottom ?? window.innerHeight,
      bar('.phone__bar')?.top ?? window.innerHeight,
      window.innerHeight,
    ),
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
