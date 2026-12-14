import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type {
  CombatantSide,
  CoverDegree,
  Encounter,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatViewReads } from './combat-view-reads';
import type { MasterLayout } from './master-layout';
import { OrderList } from './order-list/order-list';

/** The order of the combat (the master's column, tab or fold): the list, with the master's calls on it. */
@Component({
  selector: 'app-combat-order-block',
  imports: [OrderList],
  templateUrl: './combat-order-block.html',
  styleUrl: './combat-order-block.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatOrderBlock {
  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'campaignId'
        | 'info'
        | 'adjustable'
        | 'formTimes'
        | 'busy'
        | 'deathsHidden'
        | 'theatre'
        | 'wideLayout'
        | 'laptop'
        | 'coverRequest'
        | 'sheets'
        | 'deaths'
        | 'coverAgainst'
        | 'turnLabel'
        | 'turnSide'
      >
    >();
  readonly encounter = input.required<Encounter>();
  readonly layout = input.required<MasterLayout>();

  readonly adjustFor = output<string>();
  readonly reveal = output<{ id: string; hidden: boolean }>();
  readonly remove = output<string>();
  readonly loseConcentration = output<string>();
  readonly endAid = output<string>();
  readonly addCombatants = output<void>();
  readonly setSide = output<{ id: string; side: CombatantSide }>();
  readonly setCover = output<{ id: string; cover: CoverDegree }>();
  readonly setParryAsk = output<{ id: string; ask: boolean }>();
}
