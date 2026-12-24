import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** What a cast that lays a zone and hits nobody says at step 2, in the place of the ally warning: part of the page, not news. */
@Component({
  selector: 'app-area-cast-note',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    @if (shown()) {
      <div class="mr-notice mr-notice--neutral" role="note">
        <mat-icon aria-hidden="true">info</mat-icon>
        <p><strong>A conjuração não atinge ninguém.</strong> {{ more() }}</p>
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
    }
  `,
})
export class AreaCastNote {
  readonly shown = input(false);
  /** When the area's save comes, if the spell has words for it. */
  readonly more = input('');
}
