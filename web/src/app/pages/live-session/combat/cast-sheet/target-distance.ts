import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';

import type { AttackDistance } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { DistanceRow } from '../../../../core/combat/reach-mark';
import { DistanceRowView } from '../distance-row/distance-row';
import { type RayMode, RayModeView } from './ray-mode';

/** Under a chosen target of a spell that rolls to hit, without a map: how far it is, and how it is rolled from there. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-target-distance',
  imports: [DistanceRowView, RayModeView],
  template: `
    @if (row(); as r) {
      <app-distance-row [row]="r" [name]="name()" [lineId]="lineId()" [disabled]="disabled()" (picked)="picked.emit($event)" />
      @if (mode(); as m) {
        <app-ray-mode [mode]="m" />
      }
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    // The gap the attack sheet keeps between the distance and the box of the d20.
    app-ray-mode {
      margin-top: 14px;
    }
  `,
})
export class TargetDistance {
  readonly row = input.required<DistanceRow | undefined>();
  readonly name = input.required<string>();
  readonly lineId = input.required<string>();
  readonly mode = input<RayMode>();
  readonly disabled = input(false);
  readonly picked = output<AttackDistance>();
}
