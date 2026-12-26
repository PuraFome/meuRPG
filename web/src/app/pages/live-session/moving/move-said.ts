import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { TokenMover } from '../../../core/maps/token-mover';

/** How the player's last move ended, in the notice of the app: the green one when they got there, the amber one when it stopped. */
@Component({
  selector: 'app-move-said',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    @if (mover().last(); as last) {
      <div
        class="mr-notice"
        [class.mr-notice--warning]="last.notice.tone === 'stopped'"
        [class.mr-notice--success]="last.notice.tone === 'done'"
      >
        <mat-icon aria-hidden="true">{{ last.notice.tone === 'stopped' ? 'layers' : 'check_circle' }}</mat-icon>
        <p>
          @if (last.notice.lead) {
            <strong>{{ last.notice.lead }}</strong>
          }
          {{ last.notice.text }}
        </p>
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
    }

    .mr-notice {
      margin: 0;
    }
  `,
})
export class MoveSaid {
  readonly mover = input.required<TokenMover>();
}

/**
 * A move that ended after the view closed (a fight, another map, the master's switch): the map's card says it. The status region
 * is on the page from the close, before the answer arrives.
 */
@Component({
  selector: 'app-late-move',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule, MoveSaid],
  template: `
    <div role="status"><app-move-said [mover]="mover()" /></div>
    @if (mover().error(); as message) {
      <div class="mr-notice mr-notice--danger" role="alert">
        <mat-icon aria-hidden="true">error</mat-icon>
        <p>{{ message }}</p>
      </div>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class LateMove {
  readonly mover = input.required<TokenMover>();
}
