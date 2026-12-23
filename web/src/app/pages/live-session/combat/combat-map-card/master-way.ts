import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import type { MoveMode } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  type WayChoice,
  type WayValue,
  wayMode,
  waySegments,
  wayValue,
} from '../../../../core/combat/move-ways';
import { Segmented } from '../../../../shared/segmented/segmented';

/** "A pé ou voando" in the head of the master's map (#1229): a line for each creature with a choice, with its name; nothing
 * without one. */
@Component({
  selector: 'app-master-way',
  imports: [Segmented],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @for (way of rows(); track way.id) {
      <div class="card__way">
        <span aria-hidden="true">{{ way.name }}</span>
        <app-segmented [label]="way.name + ': a pé ou voando'" [segments]="way.segments" [value]="wayValue(way.selected)" (choose)="pick(way.id, $event)" />
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
      flex: 1 0 100%;
      /* The head's rows touch: the choice keeps the card's own gap from the button over it. */
      margin-top: 14px;
    }

    .card__way + .card__way {
      margin-top: var(--mr-space-2);
    }

    :host:empty {
      display: none;
    }

    .card__way {
      display: flex;
      align-items: center;
      gap: var(--mr-space-3);
      font-weight: 700;

      app-segmented {
        flex: 1;
        min-width: 0;
      }
    }
  `,
})
export class MasterWay {
  readonly choices = input<readonly (WayChoice & { readonly id: string; readonly name: string })[]>(
    [],
  );
  readonly wayChange = output<{ readonly id: string; readonly mode: MoveMode }>();

  protected readonly wayValue = wayValue;
  protected readonly rows = computed(() =>
    this.choices().map((c) => ({ ...c, segments: waySegments(c) })),
  );

  protected pick(id: string, value: WayValue): void {
    this.wayChange.emit({ id, mode: wayMode(value) });
  }
}
