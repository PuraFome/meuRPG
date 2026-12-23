import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { HitRiderCard } from './hit-rider/hit-rider-card';
import { CreatureHero } from './creature-turn/creature-hero';
import type { CombatViewReads } from './combat-view-reads';
import { MineTabs } from './mine-tabs/mine-tabs';
import { RageQuestion } from './rage-end/rage-question';
import { TurnPanel } from './turn-panel/turn-panel';

/** What `CombatPlayerTurn` reads of the view and the actions it calls. */
export type CombatPlayerTurnReads = Pick<
  CombatViewReads,
  | 'answerRider'
  | 'armorClass'
  | 'attacksLeft'
  | 'attacksPerAction'
  | 'busy'
  | 'campaignId'
  | 'contestFacts'
  | 'creatureLocked'
  | 'creatureTab'
  | 'cuttingWindow'
  | 'endTab'
  | 'laptop'
  | 'moves'
  | 'nextTurn'
  | 'ownDown'
  | 'own'
  | 'myTurn'
  | 'jointOthers'
  | 'notices'
  | 'openOpportunity'
  | 'opportunities'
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
>;

/** The player's turn: the rage question, the hit riders, and the card (the tabs, a creature's page or the turn panel). */
@Component({
  selector: 'app-combat-player-turn',
  imports: [CreatureHero, HitRiderCard, MineTabs, RageQuestion, TurnPanel],
  templateUrl: './combat-player-turn.html',
  styleUrl: './combat-player-turn.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatPlayerTurn {
  readonly reads = input.required<CombatPlayerTurnReads>();
  readonly encounter = input.required<Encounter>();
}
