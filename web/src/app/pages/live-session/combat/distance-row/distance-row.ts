import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { AttackDistance } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type DistanceRow, reachLabel } from '../../../../core/combat/reach-mark';
import { ChoiceRow } from '../../../../shared/choice-row/choice-row';

/**
 * How far the target is, in a combat without a map (nm-04, nm-05): the chips and the line that follows the choice, or, for a
 * player already beside the target, the sentence in their place. Nothing without a row. `lineId` is the line's id: the roll buttons are described by it.
 */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-distance-row',
  imports: [ChoiceRow, MatIconModule],
  template: `
    @if (row(); as r) {
      <!-- The region stays while there is a row: the sentence that takes the chips' place is said when the fight puts the two together. -->
      <div class="live" aria-live="polite">
        @if (r.together) {
          <p class="near" role="note" [id]="lineId()">
            <mat-icon aria-hidden="true">join_inner</mat-icon>
            <span><b>Vocês estão juntos</b>, a até 1,5&nbsp;m. Para se afastar, use “Gastar movimento”.</span>
          </p>
        }
      </div>
      @if (!r.together) {
        <app-choice-row
          [symmetric]="true"
          [label]="label(name())"
          [choices]="r.chips"
          [value]="r.value"
          [describedBy]="lineId()"
          [disabled]="disabled()"
          (valueChange)="picked.emit($event)"
        />
        <p class="line" [class.line--may]="r.mark === 'gavel'" [id]="lineId()" role="status">
          @if (r.mark) {
            <mat-icon aria-hidden="true">{{ r.mark }}</mat-icon>
          }
          <span>{{ r.line }}</span>
        </p>
      }
    }
  `,
  styleUrl: './distance-row.scss',
  host: { '[class.empty]': '!row()' },
})
export class DistanceRowView {
  readonly row = input.required<DistanceRow | null>();
  /** The target's name, for the group's. */
  readonly name = input.required<string>();
  readonly lineId = input.required<string>();
  /** A call that sends the choice is on its way. */
  readonly disabled = input(false);
  readonly picked = output<AttackDistance>();

  protected readonly label = reachLabel;
}
