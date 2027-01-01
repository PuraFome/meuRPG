import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { AreaPlacement } from '../../../gen/meurpg/play/v1/combat_pb';
import type { AreaFlow } from '../../core/combat/area-flow';
import { seenText } from '../../core/combat/area-text';

/**
 * The one line over the buttons of the place step of the master's dialog: why there is nothing to confirm yet, then how many
 * are in the area. A wider screen shows it only for a wall that still lacks something.
 */
@Component({
  selector: 'app-area-seen-line',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  host: { '[class.wide]': '!!flow().wall() && !flow().ready()' },
  template: `
    <p role="status">
      <mat-icon aria-hidden="true">{{ flow().ready() ? 'visibility' : 'block' }}</mat-icon>{{ text() }}
    </p>
  `,
  styles: `
    :host {
      display: none;
    }

    :host(.wide) {
      display: block;
    }

    @media (max-width: 767.98px) {
      :host {
        display: block;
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
  readonly nearFt = input(0);

  protected readonly text = computed(() => {
    const flow = this.flow();
    if (flow.wall() && !flow.ready()) {
      return flow.placed()
        ? 'Escolha o lado que queima.'
        : 'Toque no mapa para marcar onde a muralha fica.';
    }
    return seenText(flow.preview(), flow.loading(), this.placement(), this.nearFt());
  });
}
