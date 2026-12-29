import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { LogLine } from '../../../../core/combat/combat-log';

/**
 * What an area did to the master's creatures when the turn changed, on the master's page: the log's own sentences, until
 * touched or the next change of turn. The region is on the page before a notice arrives, so a screen reader says it, and
 * out of the flow until then, so the panel's column gives it no gap.
 */
@Component({
  selector: 'app-area-turn-notice',
  imports: [MatButtonModule, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.silent]': '!lines().length' },
  template: `
    <div role="status" aria-live="polite">
      @if (lines().length) {
        <div class="mr-notice mr-notice--warning" data-testid="area-notice">
          <mat-icon aria-hidden="true">texture</mat-icon>
          <div>
            @for (l of lines(); track l.id) {
              <p>{{ l.text }}.</p>
            }
          </div>
          <button matButton type="button" (click)="dismiss.emit()">Entendi</button>
        </div>
      }
    </div>
  `,
  styles: `
    :host {
      display: block;
    }

    :host.silent {
      position: absolute;
    }

    p {
      margin: 0;
    }
  `,
})
export class AreaTurnNotice {
  readonly lines = input.required<readonly LogLine[]>();
  readonly dismiss = output<void>();
}
