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

/** "A pé ou voando" in the head of the master's map (#1229): a line of its own, with the creature's name; nothing without a choice. */
@Component({
  selector: 'app-master-way',
  imports: [Segmented],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (choice(); as way) {
      <div class="card__way">
        <span aria-hidden="true">{{ way.name }}</span>
        <app-segmented [label]="way.name + ': a pé ou voando'" [segments]="segments()" [value]="wayValue(way.selected)" (choose)="pick($event)" />
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
      flex: 1 0 100%;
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
  readonly choice = input<(WayChoice & { readonly name: string }) | null>(null);
  readonly wayChange = output<MoveMode>();

  protected readonly wayValue = wayValue;
  protected readonly segments = computed(() => {
    const choice = this.choice();
    return choice ? waySegments(choice) : [];
  });

  protected pick(value: WayValue): void {
    this.wayChange.emit(wayMode(value));
  }
}
