import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/**
 * "Lendo as suas opções…": the turn's options are being read again, so an open sheet offers no roll. It lies over the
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
      @if (reading()) {
        <mat-icon aria-hidden="true">hourglass_empty</mat-icon>
        <span>Lendo as suas opções…</span>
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
  readonly reading = input.required<boolean>();
  readonly lineId = input.required<string>();
  readonly announces = input.required<boolean>();
}
