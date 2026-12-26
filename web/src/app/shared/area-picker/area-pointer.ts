import { type WritableSignal, signal } from '@angular/core';

import type { AreaPick } from '../../core/combat/area-flow';
import { samePick } from '../../core/combat/area-flow';
import { fingerAt } from './area-moves';

/** How far above the finger the template follows a dragging touch, so the finger does not cover what is chosen (PM-02a). */
export const FINGER_LIFT_PX = 44;

/** A touch that stays within this many pixels of where it went down is a tap, not a drag. */
export const TAP_SLOP_PX = 8;

/** What the pointer of the area map needs from the map. */
export interface AreaPointerHost {
  readOnly(): boolean;
  /** The pick the square under the pointer makes, `lift` pixels above it. */
  pickUnder(event: PointerEvent, lift: number): AreaPick | null;
  readonly hover: WritableSignal<AreaPick | null>;
  setHover(pick: AreaPick | null, byKey: boolean): void;
  tap(pick: AreaPick | null): void;
}

function touchLike(event: PointerEvent): boolean {
  return event.pointerType === 'touch' || event.pointerType === 'pen';
}

/**
 * The mouse and the finger on the area map: the mouse moves the template and a release places it. A still finger chooses the
 * square under itself; once it moves past 8 px it drags the template 44 px above itself, with a dotted line to it, for the rest
 * of that touch. Lifting places it.
 */
export class AreaPointer {
  /** Where the finger is, in percent of the map, while it drags. */
  readonly finger = signal<{ x: number; y: number } | null>(null);
  private touching: number | null = null;
  private start = { x: 0, y: 0 };
  private dragging = false;

  constructor(private readonly host: AreaPointerHost) {}

  down(event: PointerEvent): void {
    if (this.host.readOnly() || !touchLike(event)) {
      return;
    }
    this.touching = event.pointerId;
    this.start = { x: event.clientX, y: event.clientY };
    this.dragging = false;
    (event.currentTarget as HTMLElement).setPointerCapture?.(event.pointerId);
    this.follow(event);
  }

  move(event: PointerEvent): void {
    if (this.host.readOnly()) {
      return;
    }
    if (touchLike(event)) {
      if (this.touching === event.pointerId) {
        this.follow(event);
      }
      return;
    }
    const pick = this.host.pickUnder(event, 0);
    if (!samePick(pick, this.host.hover())) {
      this.host.setHover(pick, false);
    }
  }

  up(event: PointerEvent): void {
    if (this.host.readOnly()) {
      return;
    }
    if (touchLike(event)) {
      if (this.touching !== event.pointerId) {
        return;
      }
      this.noteDrag(event);
      this.touching = null;
      this.finger.set(null);
      this.host.tap(this.host.pickUnder(event, this.lift()));
      return;
    }
    if (event.button <= 0) {
      this.host.tap(this.host.pickUnder(event, 0));
    }
  }

  leave(event: PointerEvent): void {
    if (!touchLike(event)) {
      this.host.hover.set(null);
    }
  }

  cancel(): void {
    this.touching = null;
    this.finger.set(null);
    this.host.hover.set(null);
  }

  private follow(event: PointerEvent): void {
    this.noteDrag(event);
    this.host.setHover(this.host.pickUnder(event, this.lift()), false);
    this.finger.set(this.dragging ? fingerAt(event) : null);
  }

  private noteDrag(event: PointerEvent): void {
    this.dragging ||=
      Math.hypot(event.clientX - this.start.x, event.clientY - this.start.y) > TAP_SLOP_PX;
  }

  private lift(): number {
    return this.dragging ? FINGER_LIFT_PX : 0;
  }
}
