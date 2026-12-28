import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** "Lendo as suas opções…": the turn's options are being read again, so an open sheet offers no roll. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-options-reading',
  imports: [MatIconModule],
  template: `
    @if (reading()) {
      <p class="reading" [id]="lineId()" role="status">
        <mat-icon aria-hidden="true">hourglass_empty</mat-icon>
        <span>Lendo as suas opções…</span>
      </p>
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    .reading {
      display: flex;
      align-items: center;
      gap: var(--mr-space-2);
      margin: 0;
      font-size: var(--mr-font-14);
      line-height: 19px;
      color: var(--mr-ink-muted);
    }
  `,
})
export class OptionsReading {
  readonly reading = input.required<boolean>();
  readonly lineId = input.required<string>();
}
