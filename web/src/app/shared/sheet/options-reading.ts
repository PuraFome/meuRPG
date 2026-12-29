import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** The turn's options are being read again. */
export const OPTIONS_READING = 'Lendo as suas opções…';
/** The turn left the one a sheet is for: nothing is being read for it. */
export const TURN_PASSED = 'A vez passou. Feche a folha e abra de novo.';

/**
 * The line of a sheet that offers no roll, with why: one of the sentences above, `''` for none. It lies over the
 * words it stands for (the parent is `position: relative` and hides them), so nothing moves when it comes or goes. The
 * status element is always there, silent, for the words to be announced when they arrive; a host with a status region
 * of its own says the words there, and this line is only drawn.
 */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-options-reading',
  imports: [MatIconModule],
  template: `
    <p class="reading" [id]="lineId()" [attr.role]="announces() ? 'status' : null">
      @if (reading(); as words) {
        <mat-icon aria-hidden="true">hourglass_empty</mat-icon>
        <span>{{ words }}</span>
      }
    </p>
  `,
  styles: `
    :host {
      display: contents;
    }

    .reading {
      position: absolute;
      inset: 0 0 auto;
      pointer-events: none;
      white-space: nowrap;
      display: flex;
      align-items: center;
      gap: var(--mr-space-2);
      margin: 0;
      font-size: var(--mr-font-14);
      line-height: 19px;
      color: var(--mr-ink-muted);
    }

    .mat-icon {
      flex: none;
      width: 18px;
      height: 18px;
      font-size: var(--mr-font-18);
    }
  `,
})
export class OptionsReading {
  readonly reading = input.required<string>();
  readonly lineId = input.required<string>();
  readonly announces = input(true);
}
