import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { MineTab } from '../../../core/combat/mine';
import { CheckRow } from '../../../shared/form-fields/check-row';
import { RailPanel, SessionRail } from '../../../shared/session-rail/session-rail';
import { CombatActions } from './combat-actions';
import { CombatLogPanel } from './combat-log/combat-log-panel';
import { CombatMapCard } from './combat-map-card/combat-map-card';
import type { CombatViewReads } from './combat-view-reads';
import { CreatureBar } from './creature-turn/creature-bar';
import { MoveRow } from './move-row/move-row';
import { NoMapPanel, TheatreReaction } from './theatre/no-map-panel';
import { TargetBar } from './target-mode/target-bar';
import { OrderColumn } from './turn-panel/order-column';
import { OrderStrip } from './turn-panel/order-strip';
import { TurnBar } from './turn-panel/turn-bar';
import { ZonesPanel } from './zones-panel/zones-panel';

/** The player's board: the order, the actions rail, the map, the log, the side and the turn bar, in the grid of the page. */
@Component({
  selector: 'app-combat-player-board',
  imports: [
    CheckRow,
    CombatActions,
    CombatLogPanel,
    CombatMapCard,
    CreatureBar,
    MoveRow,
    NgTemplateOutlet,
    NoMapPanel,
    OrderColumn,
    OrderStrip,
    RailPanel,
    SessionRail,
    TargetBar,
    TheatreReaction,
    TurnBar,
    ZonesPanel,
  ],
  templateUrl: './combat-player-board.html',
  styleUrl: './combat-player-board.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatPlayerBoard {
  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'acting'
        | 'actionNote'
        | 'attacksLeft'
        | 'attacksPerAction'
        | 'beastBlock'
        | 'busy'
        | 'campaignId'
        | 'chat'
        | 'contest'
        | 'contestAttacks'
        | 'contestFacts'
        | 'creatureLocked'
        | 'creatureOptions'
        | 'creaturePending'
        | 'creatureTab'
        | 'creatureTrapNotes'
        | 'cuttingWindow'
        | 'deathNote'
        | 'deaths'
        | 'deathsHidden'
        | 'diceMode'
        | 'dicePreference'
        | 'familiar'
        | 'fogVision'
        | 'gearFlow'
        | 'image'
        | 'items'
        | 'jointOthers'
        | 'laptop'
        | 'layers'
        | 'log'
        | 'mapName'
        | 'moveRowOn'
        | 'moves'
        | 'myTurn'
        | 'offRail'
        | 'offReaction'
        | 'offerMarks'
        | 'options'
        | 'orderBelow'
        | 'own'
        | 'ownDown'
        | 'ownHitPoints'
        | 'ownPendingRoll'
        | 'ownSlots'
        | 'ownVitals'
        | 'phone'
        | 'railOn'
        | 'railTab'
        | 'railTabItems'
        | 'sheets'
        | 'showTabs'
        | 'spellDetails'
        | 'state'
        | 'stay'
        | 'stickyTurn'
        | 'tab'
        | 'tabId'
        | 'tabs'
        | 'targeting'
        | 'theatre'
        | 'turn'
        | 'turnAlert'
        | 'waiting'
        | 'wideLayout'
        | 'wild'
        | 'zoneFlow'
      >
    >();
  readonly encounter = input.required<Encounter>();

  readonly nextTurn = output<void>();
  readonly endTab = output<MineTab>();
  readonly rollCreatureDamage = output<string>();
  readonly openCreatureAttack = output<{ id: string; key: string; asReaction: boolean }>();
  readonly creatureAction = output<{ id: string; key: string }>();
  readonly standUpCreature = output<string>();
  readonly standUp = output<void>();
  readonly openAttack = output<string>();
  readonly openExtraAttack = output<string>();
  readonly takeExtra = output<string>();
  readonly askFamiliarEyes = output<void>();
  readonly useFeature = output<string>();
  readonly useRage = output<{ readonly key: string; readonly frenzy: boolean }>();
  readonly standardAction = output<string>();
  readonly rollPendingDamage = output<void>();
  readonly leaveForm = output<void>();
  readonly stayForm = output<void>();
}
