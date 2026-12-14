import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type {
  CombatantSide,
  CoverDegree,
  Encounter,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { EconomyShapes } from '../../../shared/economy-shapes/economy-shapes';
import { HeldQuestion } from '../held-questions/held-question';
import { CombatActions } from './combat-actions';
import { CombatMasterNpc } from './combat-master-npc';
import { CombatOrderBlock } from './combat-order-block';
import type { CombatViewReads } from './combat-view-reads';
import { ContestMaster } from './contest-master/contest-master';
import { DeathQuestion } from './death-question/death-question';
import { DeathSaveDue } from './death-save-due/death-save-due';
import { DeathsBlock } from './deaths-block/deaths-block';
import { HiddenRevealCard, type RevealAnswer } from './hidden-reveal/hidden-reveal-card';
import { HitRiderCard, type RiderPick } from './hit-rider/hit-rider-card';
import { JointCard } from './joint-turn/joint-card';
import { LegendaryOffers } from './legendary-card/legendary-offers';
import { ActAsCard } from './master-acts/act-as-card';
import { ActingBand } from './master-acts/acting-band';
import type { MasterLayout } from './master-layout';
import { OpportunityCard } from './opportunity/opportunity-card';
import { RageQuestion } from './rage-end/rage-question';
import { ReactionQueue } from './reaction-queue/reaction-queue';
import { ReadiedFold } from './readied-fold/readied-fold';
import { RollModeQueue } from './roll-mode/roll-mode-queue';
import { MasterSpend } from './theatre/master-spend';
import { OwnNumbers } from './turn-panel/own-numbers';
import { ZonesPanel } from './zones-panel/zones-panel';

/** "Turno": the answers that wait first (the held questions of the rolls too), then the card, the zones, the order when it is not a column, the deaths. */
@Component({
  selector: 'app-combat-master-turn',
  imports: [
    ActAsCard,
    ActingBand,
    CombatActions,
    CombatMasterNpc,
    CombatOrderBlock,
    ContestMaster,
    DeathQuestion,
    DeathSaveDue,
    DeathsBlock,
    EconomyShapes,
    HeldQuestion,
    HiddenRevealCard,
    HitRiderCard,
    JointCard,
    LegendaryOffers,
    MasterSpend,
    NgTemplateOutlet,
    OpportunityCard,
    OwnNumbers,
    RageQuestion,
    ReactionQueue,
    ReadiedFold,
    RollModeQueue,
    ZonesPanel,
  ],
  templateUrl: './combat-master-turn.html',
  styleUrl: './combat-master-turn.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatMasterTurn {
  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'acting'
        | 'actCard'
        | 'actCardHitPoints'
        | 'actCardTitle'
        | 'actFor'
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
        | 'contest'
        | 'contestAttacks'
        | 'contestFacts'
        | 'coverAgainst'
        | 'coverRequest'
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
        | 'familiar'
        | 'formTimes'
        | 'gearFlow'
        | 'held'
        | 'heldCanType'
        | 'info'
        | 'items'
        | 'laptop'
        | 'legendary'
        | 'log'
        | 'moves'
        | 'myTurn'
        | 'npcCardOn'
        | 'offRail'
        | 'offReaction'
        | 'offerLeft'
        | 'offers'
        | 'options'
        | 'own'
        | 'ownDown'
        | 'ownHitPoints'
        | 'ownPendingRoll'
        | 'ownSlots'
        | 'ownVitals'
        | 'queueFirst'
        | 'rage'
        | 'reactionStopped'
        | 'rechargeRolls'
        | 'revealSpellNames'
        | 'sheets'
        | 'spellDetails'
        | 'state'
        | 'stay'
        | 'targeting'
        | 'theatre'
        | 'turnLabel'
        | 'turnSide'
        | 'vitals'
        | 'waiting'
        | 'wideLayout'
        | 'wild'
        | 'zoneFlow'
      >
    >();
  readonly encounter = input.required<Encounter>();
  readonly layout = input.required<MasterLayout>();

  readonly answerReveal = output<RevealAnswer>();
  readonly focusOrder = output<void>();
  readonly undoMove = output<void>();
  readonly answerRider = output<RiderPick>();
  readonly endPart = output<string>();
  readonly settled = output<void>();
  readonly nextTurn = output<void>();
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
}
