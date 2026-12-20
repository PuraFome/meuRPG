import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import { reachChoices, reachLabel } from '../../../core/combat/reach-mark';
import { ChoiceRow } from '../../../shared/choice-row/choice-row';

/** The target whose distance the table says, where the map does not know it (#1475). */
export interface ReachMarkRow {
  readonly id: string;
  readonly name: string;
  /** Touch says "a mais de 1,5 m"; a ranged spell "além do alcance". */
  readonly ask: 'touch' | 'ranged';
}

/**
 * Outside a combat, for each target chosen of a ranged or touch spell whose distance no map gives: "Ao alcance" (the default) or
 * "Além do alcance", as a group of two chips under the targets. Nothing is drawn for no rows.
 */
@Component({
  selector: 'app-reach-marks',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ChoiceRow],
  template: `
    @for (r of shown(); track r.id) {
      <app-choice-row
        [label]="label(r.name)"
        [choices]="choices(r.ask)"
        [value]="beyond().includes(r.id)"
        (valueChange)="mark.emit({ id: r.id, beyond: $event })"
      />
    }
  `,
  styles: ':host { display: contents; }',
})
export class ReachMarks {
  readonly rows = input.required<readonly ReachMarkRow[]>();
  /** The targets marked beyond reach. */
  readonly beyond = input<readonly string[]>([]);
  /** Only the row of this target, when it is set (the mark in the row of its target). */
  readonly only = input('');
  readonly mark = output<{ id: string; beyond: boolean }>();

  protected readonly shown = computed(() =>
    this.rows().filter((r) => !this.only() || r.id === this.only()),
  );
  protected readonly label = reachLabel;
  protected readonly choices = reachChoices;
}
