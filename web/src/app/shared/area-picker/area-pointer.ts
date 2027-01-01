import type { WritableSignal } from '@angular/core';

import type { AreaPick } from '../../core/combat/area-flow';
import { samePick } from '../../core/combat/area-flow';

/** What the pointer of the area map needs from the map. */
export interface AreaPointerHost {
  readOnly(): boolean;
  /** The pick the square under the pointer makes. */
  pickUnder(event: MouseEvent): AreaPick | null;
  readonly hover: WritableSignal<AreaPick | null>;
  setHover(pick: AreaPick | null, byKey: boolean): void;
  tap(pick: AreaPick | null): void;
}

function touchLike(kind: string): boolean {
  return kind === 'touch' || kind === 'pen';
}

/**
 * The mouse and the finger on the area map: the mouse moves the template and a release places it. A finger or a pen chooses on
 * the browser's own `click`, which a pan, a pinch, a long press and the touch that stops a scroll do not make.
 */
export class AreaPointer {
  /** Older Safari's click has no `pointerType`: the last pointer that went down says it. */
  private last = '';

  constructor(private readonly host: AreaPointerHost) {}

  down(event: PointerEvent): void {
    this.last = event.pointerType;
  }

  move(event: PointerEvent): void {
    if (this.host.readOnly() || touchLike(event.pointerType)) {
      return;
    }
    const pick = this.host.pickUnder(event);
    if (!samePick(pick, this.host.hover())) {
      this.host.setHover(pick, false);
    }
  }

  up(event: PointerEvent): void {
    if (!this.host.readOnly() && !touchLike(event.pointerType) && event.button <= 0) {
      this.host.tap(this.host.pickUnder(event));
    }
  }

  click(event: MouseEvent): void {
    const kind = (event as PointerEvent).pointerType || this.last;
    if (!this.host.readOnly() && touchLike(kind)) {
      this.host.tap(this.host.pickUnder(event));
    }
  }

  leave(event: PointerEvent): void {
    if (!touchLike(event.pointerType)) {
      this.host.hover.set(null);
    }
  }

  cancel(): void {
    this.host.hover.set(null);
  }
}
