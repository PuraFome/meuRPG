import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  input,
} from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/**
 * Why the place or the cast of an area was refused, under the map. The map, its legend and the step buttons push it below the
 * fold of the sheet, so it scrolls itself into view when it appears (not while a place is picked on the map); the focus stays where it was. The screen draws it in an
 * `@if` on the text: a new refusal is a new notice.
 */
@Component({
  selector: 'app-area-refusal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    <div class="mr-notice mr-notice--danger" role="alert">
      <mat-icon aria-hidden="true">{{ held() ? 'block' : 'error' }}</mat-icon>
      <p>{{ text() }}</p>
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
  `,
})
export class AreaRefusal {
  readonly text = input.required<string>();
  /** The square is held by a creature: not an error, another square will do. */
  readonly held = input(false);
  /** Said after a tap on the map, which nothing moves: the notice stays where it is. */
  readonly still = input(false);

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    afterNextRender(() => {
      if (!this.still()) {
        host.scrollIntoView?.({ block: 'nearest' });
      }
    });
  }
}
