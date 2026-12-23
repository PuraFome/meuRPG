import type { ElementRef, Signal } from '@angular/core';

import type { Square } from '../../../../core/combat/combat-grid';
import { type ScrollBox, centreScroll, keepInViewScroll } from './move-page-view';

/** Scrolls the map of the "Mover" page inside its frame; nothing in the wide layout, where the map fits. */
export class MapScroll {
  constructor(
    private readonly scroller: Signal<ElementRef<HTMLElement> | undefined>,
    private readonly cell: Signal<number>,
    private readonly wide: Signal<boolean>,
  ) {}

  /** Scrolls the map so the square is in the middle of the visible part. */
  centreOn(sq: Square): void {
    this.to((box) => centreScroll(sq, this.cell(), box));
  }

  /** Brings the square into view when it is not. */
  keepInView(sq: Square): void {
    this.to((box) => keepInViewScroll(sq, this.cell(), box));
  }

  /** Scrolls to where `target` says, given the part of the map the scroller shows. */
  private to(target: (box: ScrollBox) => { left: number; top: number }): void {
    const el = this.scroller()?.nativeElement;
    if (!el || this.wide()) {
      return;
    }
    const at = target({
      left: el.scrollLeft,
      top: el.scrollTop,
      width: el.clientWidth,
      height: el.clientHeight,
    });
    el.scrollLeft = at.left;
    el.scrollTop = at.top;
  }
}
