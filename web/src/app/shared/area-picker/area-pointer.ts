import type { WritableSignal } from '@angular/core';

import type { AreaPick } from '../../core/combat/area-flow';
import { samePick } from '../../core/combat/area-flow';

/** A touch that stays within this many pixels of where it went down is a tap, not a pan. */
export const TAP_SLOP_PX = 8;

/** What the pointer of the area map needs from the map. */
export interface AreaPointerHost {
  readOnly(): boolean;
  /** The pick the square under the pointer makes. */
  pickUnder(event: PointerEvent): AreaPick | null;
  readonly hover: WritableSignal<AreaPick | null>;
  setHover(pick: AreaPick | null, byKey: boolean): void;
  tap(pick: AreaPick | null): void;
}

function touchLike(event: PointerEvent): boolean {
  return event.pointerType === 'touch' || event.pointerType === 'pen';
}

/**
 * The mouse and the finger on the area map: the mouse moves the template and a release places it. A finger that stays still
 * chooses the square under it; one that moves pans the window, which the browser does, and chooses nothing.
 */
export class AreaPointer {
  private touching: number | null = null;
  private start = { x: 0, y: 0 };

  constructor(private readonly host: AreaPointerHost) {}

  down(event: PointerEvent): void {
    if (this.host.readOnly() || !touchLike(event)) {
      return;
    }
    this.touching = event.pointerId;
    this.start = { x: event.clientX, y: event.clientY };
  }

  move(event: PointerEvent): void {
    if (this.host.readOnly()) {
      return;
    }
    if (touchLike(event)) {
      this.dropPan(event);
      return;
    }
    const pick = this.host.pickUnder(event);
    if (!samePick(pick, this.host.hover())) {
      this.host.setHover(pick, false);
    }
  }

  up(event: PointerEvent): void {
    if (this.host.readOnly()) {
      return;
    }
    if (touchLike(event)) {
      this.dropPan(event);
      if (this.touching === event.pointerId) {
        this.touching = null;
        this.host.tap(this.host.pickUnder(event));
      }
      return;
    }
    if (event.button <= 0) {
      this.host.tap(this.host.pickUnder(event));
    }
  }

  leave(event: PointerEvent): void {
    if (!touchLike(event)) {
      this.host.hover.set(null);
    }
  }

  /** Also what the browser says when it takes the touch to scroll. */
  cancel(): void {
    this.touching = null;
    this.host.hover.set(null);
  }

  private dropPan(event: PointerEvent): void {
    const far = Math.hypot(event.clientX - this.start.x, event.clientY - this.start.y);
    if (this.touching === event.pointerId && far > TAP_SLOP_PX) {
      this.touching = null;
    }
  }
}
