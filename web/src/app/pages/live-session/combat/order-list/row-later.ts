// The second line of a closed row whose corrected initiative waits (#1668): "19 na rodada 3".
import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** It takes a line of its own, so the first one keeps its ellipsis (the row's line wraps while this is there). */
@Component({
  selector: 'app-row-later',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `<mat-icon aria-hidden="true">schedule</mat-icon>{{ total() }} na rodada {{ round() }}`,
  styles: `
    :host {
      display: inline-flex;
      flex: 0 0 100%;
      align-items: center;
      gap: 4px;
      color: var(--mr-ink);
      font-weight: 500;
      white-space: nowrap;
    }

    .mat-icon {
      width: 14px;
      height: 14px;
      font-size: var(--mr-font-14);
    }
  `,
})
export class RowLater {
  readonly total = input.required<number>();
  readonly round = input.required<number>();
}
