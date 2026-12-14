import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import {
  type CombatantSide,
  type CoverDegree,
  type Encounter,
  EncounterStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { SessionRail, RailPanel } from '../../../shared/session-rail/session-rail';
import { TrapDamages } from '../traps/trap-damages/trap-damages';
import { CombatBar } from './combat-bar/combat-bar';
import { CombatMapCard } from './combat-map-card/combat-map-card';
import { CombatMasterMap } from './combat-master-map';
import { CombatMasterNpc } from './combat-master-npc';
import { CombatMasterTabbed } from './combat-master-tabbed';
import { CombatMasterTurn } from './combat-master-turn';
import { CombatMore, type CombatMapTabs } from './combat-more';
import { CombatOrderBlock } from './combat-order-block';
import { CombatSummary } from './combat-summary/combat-summary';
import type { CombatViewReads } from './combat-view-reads';
import { type RevealAnswer } from './hidden-reveal/hidden-reveal-card';
import { type RiderPick } from './hit-rider/hit-rider-card';
import { InitiativeSetup } from './initiative-setup/initiative-setup';
import { InitiativeSide } from './initiative-side/initiative-side';
import type { MasterLayout } from './master-layout';
import { MovePage } from './move-page/move-page';
import { SurpriseCard } from './surprise-card/surprise-card';
import { CoverPanel } from './theatre/cover-panel';

/** The master's side of the combat by its status: the initiative (SETUP), the running combat (ACTIVE) and the summary (ENDED). */
@Component({
  selector: 'app-combat-master-page',
  imports: [
    CombatBar,
    CombatMapCard,
    CombatMasterMap,
    CombatMasterNpc,
    CombatMasterTabbed,
    CombatMasterTurn,
    CombatMore,
    CombatOrderBlock,
    CombatSummary,
    CoverPanel,
    InitiativeSetup,
    InitiativeSide,
    MatButtonModule,
    MatIconModule,
    MovePage,
    NgTemplateOutlet,
    RailPanel,
    SessionRail,
    SurpriseCard,
    TrapDamages,
  ],
  templateUrl: './combat-master-page.html',
  styleUrl: './combat-master-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatMasterPage {
  protected readonly Status = EncounterStatus;

  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'actCard'
        | 'actCardHitPoints'
        | 'actCardTitle'
        | 'actFor'
        | 'acting'
        | 'actingShapes'
        | 'actionNote'
        | 'adjustable'
        | 'attacksLeft'
        | 'attacksPerAction'
        | 'autoLeft'
        | 'beastBlock'
        | 'busy'
        | 'campaignId'
        | 'canUndoMove'
        | 'chat'
        | 'contest'
        | 'contestAttacks'
        | 'contestFacts'
        | 'coverAgainst'
        | 'coverRequest'
        | 'coverTargets'
        | 'creatureLocked'
        | 'creatureOptions'
        | 'creaturePending'
        | 'creatureTab'
        | 'creatureTrapNotes'
        | 'cuttingWindow'
        | 'deathDue'
        | 'deaths'
        | 'deathsHidden'
        | 'diceMode'
        | 'dicePreference'
        | 'dying'
        | 'everyone'
        | 'familiar'
        | 'formTimes'
        | 'gearFlow'
        | 'held'
        | 'heldCanRoll'
        | 'heldCanType'
        | 'idleOnTurn'
        | 'image'
        | 'info'
        | 'initiative'
        | 'items'
        | 'joint'
        | 'laptop'
        | 'layers'
        | 'legendary'
        | 'legendaryLeft'
        | 'log'
        | 'mapName'
        | 'moves'
        | 'myTurn'
        | 'npcCardOn'
        | 'offRail'
        | 'offReaction'
        | 'offerLeft'
        | 'offerMarks'
        | 'offers'
        | 'options'
        | 'owed'
        | 'own'
        | 'ownDown'
        | 'ownHitPoints'
        | 'ownPendingRoll'
        | 'ownSlots'
        | 'ownVitals'
        | 'phone'
        | 'queueFirst'
        | 'rage'
        | 'reactionStopped'
        | 'rechargeRolls'
        | 'refreshed'
        | 'revealSpellNames'
        | 'sessionNumber'
        | 'sheets'
        | 'spellDetails'
        | 'state'
        | 'stay'
        | 'sunFlow'
        | 'sunPainting'
        | 'targeting'
        | 'theatre'
        | 'traps'
        | 'turnKey'
        | 'turnLabel'
        | 'turnSide'
        | 'unplaced'
        | 'vitals'
        | 'waitNote'
        | 'waitWhy'
        | 'waiting'
        | 'wideLayout'
        | 'wild'
        | 'zoneFlow'
      >
    >();
  readonly encounter = input.required<Encounter>();
  readonly layout = input.required<MasterLayout>();
  readonly mapTabs = input.required<CombatMapTabs>();

  readonly answerReveal = output<RevealAnswer>();
  readonly focusOrder = output<void>();
  readonly undoMove = output<void>();
  readonly answerRider = output<RiderPick>();
  readonly endPart = output<string>();
  readonly settled = output<void>();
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
  readonly adjustFor = output<string>();
  readonly reveal = output<{ id: string; hidden: boolean }>();
  readonly remove = output<string>();
  readonly loseConcentration = output<string>();
  readonly endAid = output<string>();
  readonly addCombatants = output<void>();
  readonly setSide = output<{ id: string; side: CombatantSide }>();
  readonly setCover = output<{ id: string; cover: CoverDegree }>();
  readonly setParryAsk = output<{ id: string; ask: boolean }>();
  readonly nextTurn = output<boolean>();
  readonly setSunlight = output<boolean>();
  readonly endCombat = output<void>();
  readonly place = output<string>();
  readonly counted = output<number>();
  readonly begin = output<void>();
  readonly leave = output<void>();
}
