import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
} from '@angular/core';

import type { Sentence } from '../../../../core/combat/zone-move-list-spec';
import { AreaNotice } from '../../../../shared/area-picker/area-notice';

/** The words of a picked square: the headline, the lines under it and the warning about an ally. */
export interface MoveSummaryView {
  readonly strong: string;
  readonly lines: readonly string[];
  readonly warning: Sentence | null;
}

/**
 * What the pick of a zone's move says (a sphere or an area that is laid again), in a live region that is in the page before the
 * first pick. A new summary is scrolled into view, past the foot of a short screen, unless nothing may move (`still`).
 */
@Component({
  selector: 'app-move-summary',
  imports: [AreaNotice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="region" role="status">
      @if (view()?.strong) {
        <div class="summary">
          <strong>{{ view()?.strong }}</strong>
          @for (line of view()?.lines; track line) {
            <span>{{ line }}</span>
          }
        </div>
        @if (view()?.warning; as warning) {
          <app-area-notice [notice]="warning" />
        }
      }
    </div>
  `,
  styles: `
    :host {
      display: block;
    }

    .region {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-3);
    }

    .summary {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-1);
      padding: var(--mr-space-3);
      border: 1px solid var(--mr-rule);
      border-radius: var(--mr-radius-md, 8px);
      font-size: var(--mr-font-15);
      line-height: 20px;
    }
  `,
})
export class MoveSummary {
  readonly view = input<MoveSummaryView | null>(null);
  /** On a phone: nothing scrolls after a tap on the map. */
  readonly still = input(false);

  /** The words alone: the combat updates without changing them, and then nothing scrolls. */
  private readonly said = computed(() => {
    const view = this.view();
    return view?.strong ? [view.strong, ...view.lines, view.warning?.strong ?? ''].join(' ') : '';
  });

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    const injector = inject(Injector);
    effect(() => {
      if (this.said() && !this.still()) {
        afterNextRender(() => host.scrollIntoView?.({ block: 'nearest' }), { injector });
      }
    });
  }
}
