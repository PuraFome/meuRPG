import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { Fold } from '../../../shared/fold/fold';
import type { RestBeforeRow } from './rest-changes';

/**
 * "Como estava antes": under the done line of the master's rest card, folded, the numbers a rest changed, so a rest taken by
 * mistake is put right by hand in "Ajustar" (RN-02). It only shows what it is given, and nothing with no rows.
 */
@Component({
  selector: 'app-rest-before',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Fold],
  templateUrl: './rest-before.html',
  styleUrl: './rest-before.scss',
})
export class RestBefore {
  readonly rows = input.required<readonly RestBeforeRow[]>();
  /** One entry per rest, so a new one is drawn afresh, folded. */
  protected readonly rests = computed(() => (this.rows().length ? [this.rows()] : []));
}
