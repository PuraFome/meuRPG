import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { AreaPlacement } from '../../../gen/meurpg/play/v1/combat_pb';
import type { AreaFlow } from '../../core/combat/area-flow';
import { notPlacedReason, seenText } from '../../core/combat/area-text';

/**
 * The line over the buttons of the place step of the master's dialog, on a phone alone (a wider screen says it beside the
 * map): why there is nothing to confirm yet, then how many are in the area. A wall has its own line.
 */
@Component({
  selector: 'app-area-seen-line',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    @if (flow().step() !== 'list' && !flow().wall()) {
      <p role="status">
        <mat-icon aria-hidden="true">{{ flow().placed() ? 'visibility' : 'block' }}</mat-icon>{{ text() }}
      </p>
    }
  `,
  styles: `
    :host {
      display: none;
    }

    @media (max-width: 767.98px) {
      :host {
        display: block;
        flex: 1 1 100%;
      }
    }

    p {
      display: flex;
      align-items: center;
      gap: 6px;
      margin: 0;
      font-size: var(--mr-font-14);
      font-weight: 500;
    }

    mat-icon {
      flex: none;
      width: 16px;
      height: 16px;
      font-size: var(--mr-font-16);
    }
  `,
})
export class AreaSeenLine {
  readonly flow = input.required<AreaFlow>();
  readonly placement = input.required<AreaPlacement>();

  protected readonly text = computed(() =>
    this.flow().placed()
      ? seenText(this.flow().preview()?.targets.length)
      : notPlacedReason(this.placement()),
  );
}
