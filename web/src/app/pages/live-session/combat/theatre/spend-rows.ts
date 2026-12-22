import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { JumpMode } from '../../../../core/combat/jump-plan';
import { type Segment, Segmented } from '../../../../shared/segmented/segmented';
import { KINDS, MODES } from '../move-page/move-page-view';
import type { SpendChoice } from './spend-choice';

let nextId = 0;

const RUNS: readonly Segment<'run' | 'stand'>[] = [
  { value: 'run', label: 'Com corrida', icon: 'directions_run' },
  { value: 'stand', label: 'Parado', icon: 'man' },
];

/**
 * The choices above the number of a combat without a map (#1170): "Andar | Saltar", and, in "Saltar", the kind and the running
 * start. They exist only when the creature has jump limits. A prone creature's "Saltar" is off with its reason under the row
 * (#1164); the reason's `status` is there from the start, for one that falls with the screen open.
 */
@Component({
  selector: 'app-spend-rows',
  imports: [MatIconModule, Segmented],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (choice().view(); as v) {
      @if (v.hasJump) {
        <div class="mode">
          <app-segmented label="Como se mover" [segments]="modes()" [value]="v.jumping ? 'jump' : 'walk'" [describedBy]="whyId" (choose)="choice().setMode($event)" />
          <div role="status">
            @if (v.jumpOff) {
              <p class="why" [id]="whyId"><mat-icon aria-hidden="true">block</mat-icon><span>Levante-se antes de saltar.</span></p>
            }
          </div>
        </div>
        @if (v.jumping) {
          <app-segmented label="Tipo de salto" [segments]="kinds" [value]="v.kind" (choose)="choice().setKind($event)" />
          <app-segmented label="Corrida antes do salto" [segments]="runs" [value]="v.running ? 'run' : 'stand'" (choose)="run($event)" />
        }
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: inherit;
    }

    :host:empty {
      display: none;
    }

    .why {
      display: flex;
      align-items: flex-start;
      gap: 6px;
      margin: 6px 0 0;
      font-size: var(--mr-font-15);
      line-height: 20px;
      color: var(--mr-ink-muted);

      mat-icon {
        flex: none;
        width: 18px;
        height: 18px;
        font-size: var(--mr-font-18);
      }
    }
  `,
})
export class SpendRows {
  readonly choice = input.required<SpendChoice>();
  protected readonly whyId = `spend-why-${nextId++}`;
  protected readonly kinds: readonly Segment<JumpMode>[] = KINDS;
  protected readonly runs = RUNS;
  protected readonly modes = computed(() => {
    const off = this.choice().view().jumpOff;
    return MODES.map((m) => (m.value === 'jump' ? { ...m, disabled: off } : m));
  });

  protected run(value: 'run' | 'stand'): void {
    this.choice().setRunning(value === 'run');
  }
}
