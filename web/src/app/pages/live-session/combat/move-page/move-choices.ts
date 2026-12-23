import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { MoveMode } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { JumpMode } from '../../../../core/combat/jump-plan';
import {
  type WayChoice,
  type WayValue,
  wayMode,
  waySegments,
  wayValue,
} from '../../../../core/combat/move-ways';
import { Segmented } from '../../../../shared/segmented/segmented';
import { KINDS, MODES } from './move-page-view';

let nextId = 0;

/**
 * The choices above the map of the "Mover" page: "A pé | Voando" (#1229), when the server offers it; "Andar | Saltar", not in
 * the air; the kind of jump. A prone creature's "Saltar" and "Voando" are off with one reason under the rows (#1164), whose
 * `status` is on the page from the start, for one that falls with it open.
 */
@Component({
  selector: 'app-move-choices',
  imports: [MatIconModule, Segmented],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (choice(); as c) {
      <app-segmented class="move__seg" label="A pé ou voando" [segments]="ways()" [value]="wayValue(c.selected)" [describedBy]="c.takeOffBlocked ? whyId : ''" (choose)="pickWay($event)" />
    }
    @if (jumps() && !flying()) {
      <app-segmented class="move__seg" label="Como se mover" [segments]="modes()" [value]="jumping() ? 'jump' : 'walk'" [describedBy]="standUpFirst() ? whyId : ''" (choose)="modeChange.emit($event)" />
      @if (jumping()) {
        <app-segmented class="move__seg" label="Tipo de salto" [segments]="kinds" [value]="kind()" (choose)="kindChange.emit($event)" />
      }
    }
    <div role="status">
      @if (why()) {
        <p class="move__why" [id]="whyId"><mat-icon aria-hidden="true">block</mat-icon><span>{{ why() }}</span></p>
      }
    </div>
  `,
  styleUrl: './move-choices.scss',
})
export class MoveChoices {
  readonly choice = input<WayChoice | null>(null);
  /** "Andar | Saltar" exists: the creature has jump limits. */
  readonly jumps = input(false);
  /** A player may not jump until it stands up (`JumpLimits.stand_up_first`). */
  readonly standUpFirst = input(false);
  readonly jumping = input(false);
  readonly kind = input.required<JumpMode>();

  readonly wayChange = output<MoveMode>();
  readonly modeChange = output<'walk' | 'jump'>();
  readonly kindChange = output<JumpMode>();

  protected readonly whyId = `move-why-${nextId++}`;
  protected readonly kinds = KINDS;
  protected readonly wayValue = wayValue;
  protected readonly flying = computed(() => this.choice()?.selected === MoveMode.FLY);
  protected readonly ways = computed(() => {
    const c = this.choice();
    return c ? waySegments(c) : [];
  });
  protected readonly modes = computed(() =>
    MODES.map((m) => (m.value === 'jump' ? { ...m, disabled: this.standUpFirst() } : m)),
  );
  /** Why "Saltar" (and, for a creature that may choose, "Voando") is off, or `''`. */
  protected readonly why = computed(() => {
    if (this.choice()?.takeOffBlocked) {
      return 'Levante-se antes de saltar ou voar.';
    }
    return this.standUpFirst() && !this.flying() ? 'Levante-se antes de saltar.' : '';
  });

  protected pickWay(value: WayValue): void {
    this.wayChange.emit(wayMode(value));
  }
}
