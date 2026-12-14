import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import type {
  CombatantSide,
  CoverDegree,
  Encounter,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { Fold } from '../../../shared/fold/fold';
import { TabList } from '../../../shared/tab-list/tab-list';
import { CombatBar } from './combat-bar/combat-bar';
import { NextTurn } from './combat-bar/next-turn';
import { SunSwitch } from './combat-bar/sun-switch';
import { CombatMasterMap } from './combat-master-map';
import { CombatMasterTurn } from './combat-master-turn';
import { CombatMore, type CombatMapTabs } from './combat-more';
import { CombatOrderBlock } from './combat-order-block';
import type { CombatViewReads } from './combat-view-reads';
import { type RevealAnswer } from './hidden-reveal/hidden-reveal-card';
import { type RiderPick } from './hit-rider/hit-rider-card';
import type { MasterLayout } from './master-layout';
import { TargetBar } from './target-mode/target-bar';
import { CoverPanel } from './theatre/cover-panel';

/** Under 1024 px: "Turno · Ordem · Mapa", the other panels in "Mais" at the end of "Turno", and the fixed bar with "Próximo turno". */
@Component({
  selector: 'app-combat-master-tabbed',
  imports: [
    CombatBar,
    CombatMasterMap,
    CombatMasterTurn,
    CombatMore,
    CombatOrderBlock,
    CoverPanel,
    Fold,
    MatIconModule,
    NextTurn,
    SunSwitch,
    TabList,
    TargetBar,
  ],
  templateUrl: './combat-master-tabbed.html',
  styleUrl: './combat-master-tabbed.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatMasterTabbed {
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
        | 'heldCanType'
        | 'idleOnTurn'
        | 'image'
        | 'info'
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
        | 'revealSpellNames'
        | 'sheets'
        | 'spellDetails'
        | 'state'
        | 'stay'
        | 'sunFlow'
        | 'sunPainting'
        | 'targeting'
        | 'theatre'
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
}
