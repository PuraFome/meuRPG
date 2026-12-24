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

import type { SphereMoveView } from '../../../../core/combat/sphere-move';
import { AreaNotice } from '../../../../shared/area-picker/area-notice';

/**
 * What the pick of the sphere's move says, in a live region that is in the page before the first pick: the distance or whom it
 * hits, and the warning about an ally. A new summary is scrolled into view, past the foot of a short phone.
 */
@Component({
  selector: 'app-sphere-summary',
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
export class SphereSummary {
  readonly view = input<SphereMoveView | null>(null);

  /** The words alone: the combat updates without changing them, and then nothing scrolls. */
  private readonly said = computed(() => {
    const view = this.view();
    return view?.strong ? [view.strong, ...view.lines, view.warning?.strong ?? ''].join(' ') : '';
  });

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    const injector = inject(Injector);
    effect(() => {
      if (this.said()) {
        afterNextRender(() => host.scrollIntoView?.({ block: 'nearest' }), { injector });
      }
    });
  }
}
