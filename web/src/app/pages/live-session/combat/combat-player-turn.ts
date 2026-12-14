import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { MineTab } from '../../../core/combat/mine';
import { HitRiderCard, type RiderPick } from './hit-rider/hit-rider-card';
import { CreatureHero } from './creature-turn/creature-hero';
import type { CombatViewReads } from './combat-view-reads';
import { MineTabs } from './mine-tabs/mine-tabs';
import { RageQuestion } from './rage-end/rage-question';
import { TurnPanel } from './turn-panel/turn-panel';

/** The player's turn: the rage question, the hit riders, and the card (the tabs, a creature's page or the turn panel). */
@Component({
  selector: 'app-combat-player-turn',
  imports: [CreatureHero, HitRiderCard, MineTabs, RageQuestion, TurnPanel],
  templateUrl: './combat-player-turn.html',
  styleUrl: './combat-player-turn.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatPlayerTurn {
  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'armorClass'
        | 'attacksLeft'
        | 'attacksPerAction'
        | 'busy'
        | 'campaignId'
        | 'contestFacts'
        | 'creatureLocked'
        | 'creatureTab'
        | 'cuttingWindow'
        | 'laptop'
        | 'moves'
        | 'notices'
        | 'options'
        | 'orderBelow'
        | 'ownConcentration'
        | 'ownHitPoints'
        | 'ownMaxHp'
        | 'ownSlots'
        | 'ownVitals'
        | 'partAsking'
        | 'rage'
        | 'showTabs'
        | 'stickyTurn'
        | 'tab'
        | 'tabId'
        | 'tabs'
        | 'theatre'
        | 'trapNote'
        | 'turn'
        | 'turnAlert'
        | 'waiting'
        | 'opportunities'
      >
    >();
  readonly encounter = input.required<Encounter>();

  readonly nextTurn = output<void>();
  readonly openAttack = output<string>();
  readonly answerRider = output<RiderPick>();
  readonly endTab = output<MineTab>();
}
