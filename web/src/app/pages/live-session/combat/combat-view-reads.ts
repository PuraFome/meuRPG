import type { Signal, TemplateRef, WritableSignal } from '@angular/core';
import type { TurnAlert } from '../../../core/combat/turn-alert';
import type { TurnOptionsState } from '../../../core/combat/turn-options-state';
import type { opportunityAttacks, trapNote } from '../../../core/combat/combat-derived';
import type { TabItem } from '../../../shared/tab-list/tab-list';
import type { FogView } from '../../../core/maps/fog-view';
import type { CombatNotices } from './combat-notices';
import type { DiceMode, DicePreference } from '../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import type {
  Combatant,
  CombatantSide,
  CoverDegree,
  CoverSource,
  GetTurnOptionsResponse,
  PendingDamage,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import type {
  ContestAttackOption,
  ContestTurnState,
} from '../../../../gen/meurpg/play/v1/contest_types_pb';
import type { Creature, SpellDetails } from '../../../../gen/meurpg/rules/v1/rules_pb';
import type { jointTurn } from '../../../core/combat/joint-turn';
import type { coverTargets, everyoneStanding } from '../../../core/combat/theatre';
import type { vitalsPool } from '../../../core/combat/form-pool';
import type { HeldQuestions } from '../../../core/held-rolls/held-questions';
import type { EconomyShape } from '../../../shared/economy-shapes/economy-shapes';
import type { ZoneFlow } from './zone-flow';
import type { CombatLogState } from '../../../core/combat/combat-log-state';
import type { CombatState } from '../../../core/combat/combat-state';
import type { RechargeRoll } from '../../../core/combat/combat-derived';
import type { CreatureOptionsState } from '../../../core/combat/creature-options-state';
import type { GearFlow } from '../../../core/combat/gear-flow';
import type { MineTab } from '../../../core/combat/mine';
import type { MapLayers } from '../../../core/maps/layers';
import type { VitalsVm } from '../../../core/play/live-session.types';
import type { PactSlotsVm, SlotUsageVm } from '../../../core/play/resource-usage.types';
import type { TrapBoard } from '../../../core/traps/trap-board';
import type { FallNote } from '../../../core/traps/trap-log';
import type { OfferMark } from '../../../shared/combat-map/combat-map';
import type { CombatDeaths } from './combat-deaths';
import type { CombatantInfo } from './combat-info';
import type { CombatInitiative } from './combat-initiative';
import type { CombatItems } from './combat-items';
import type { CombatOffers } from './combat-offers';
import type { CombatRage } from './combat-rage';
import type { CombatSheets } from './combat-sheets';
import type { ContestHost } from './contest-host';
import type { LegendaryFlow } from './legendary-card/legendary-flow';
import type { MoveFlow } from './move-flow';
import type { SunlightFlow } from './sunlight-flow';
import type { TargetFlow } from './target-mode/target-flow';

/**
 * What the combat view's children read of it: the view's own signals, computeds and flow holders, the very same
 * instances (the view builds `reads` from its own fields), so a child reads what the view reads and nothing is copied.
 */
export interface CombatViewReads {
  readonly campaignId: Signal<string>;
  readonly state: Signal<CombatState>;
  readonly diceMode: Signal<DiceMode>;
  readonly dicePreference: Signal<DicePreference>;
  readonly info: Signal<ReadonlyMap<string, CombatantInfo>>;
  readonly adjustable: Signal<Set<string>>;
  readonly formTimes: Signal<Map<string, string>>;
  readonly busy: Signal<boolean>;
  readonly deathsHidden: Signal<boolean>;
  readonly theatre: Signal<boolean>;
  readonly wideLayout: Signal<boolean>;
  readonly laptop: Signal<boolean>;
  readonly coverRequest: WritableSignal<{ id: string; n: number } | null>;
  readonly coverAgainst: Signal<Map<string, { cover: CoverDegree; source: CoverSource }>>;
  readonly turnLabel: Signal<string>;
  readonly turnSide: Signal<CombatantSide>;
  readonly options: Signal<GetTurnOptionsResponse | null>;
  readonly reactionStopped: Signal<boolean>;
  readonly rechargeRolls: Signal<RechargeRoll[]>;
  readonly npcCardOn: Signal<Combatant | null>;
  readonly image: Signal<{ url: string; width: number; height: number } | null>;
  readonly mapName: Signal<string>;
  readonly layers: Signal<MapLayers>;
  readonly offerMarks: Signal<readonly OfferMark[]>;
  readonly acting: Signal<Combatant | null>;
  readonly sunPainting: WritableSignal<boolean>;
  readonly unplaced: Signal<Combatant[]>;
  readonly creatureTab: Signal<MineTab | null>;
  readonly creatureLocked: Signal<string>;
  readonly creaturePending: (id: string) => PendingDamage | null;
  readonly creatureTrapNotes: Signal<Map<string, FallNote>>;
  readonly myTurn: Signal<boolean>;
  readonly own: Signal<Combatant | null>;
  readonly ownDown: Signal<boolean>;
  readonly cuttingWindow: Signal<boolean>;
  readonly attacksLeft: Signal<number>;
  readonly attacksPerAction: Signal<number>;
  readonly ownSlots: Signal<{ usage: readonly SlotUsageVm[]; pact: PactSlotsVm | null }>;
  readonly spellDetails: Signal<ReadonlyMap<string, SpellDetails>>;
  readonly actionNote: Signal<string>;
  readonly ownPendingRoll: Signal<PendingDamage | null>;
  readonly waiting: Signal<{ readonly title: string; readonly detail: string } | null>;
  readonly familiar: Signal<string | null>;
  readonly wild: Signal<{
    readonly key: string;
    readonly detail: string;
    readonly reason: string;
  } | null>;
  readonly ownVitals: Signal<VitalsVm | null>;
  readonly stay: Signal<{ readonly detail: string; readonly reason: string } | null>;
  readonly contestAttacks: Signal<ContestAttackOption[]>;
  readonly contestFacts: Signal<ContestTurnState | undefined>;
  readonly beastBlock: Signal<Creature | null>;
  readonly offRail: Signal<Combatant | null>;
  readonly offReaction: Signal<Combatant | null>;
  readonly sheets: CombatSheets;
  readonly deaths: CombatDeaths;
  readonly offers: CombatOffers;
  readonly rage: CombatRage;
  readonly moves: MoveFlow;
  readonly targeting: TargetFlow;
  readonly sunFlow: SunlightFlow;
  readonly log: CombatLogState;
  readonly legendary: LegendaryFlow;
  readonly creatureOptions: CreatureOptionsState;
  readonly gearFlow: GearFlow;
  readonly items: CombatItems;
  readonly contest: ContestHost;
  readonly actCard: Signal<Combatant | null>;
  readonly actCardTitle: Signal<string>;
  readonly actCardHitPoints: Signal<ReturnType<typeof vitalsPool> | null>;
  readonly actFor: WritableSignal<string | null>;
  readonly actingShapes: Signal<EconomyShape[]>;
  readonly ownHitPoints: Signal<ReturnType<typeof vitalsPool> | null>;
  readonly queueFirst: Signal<boolean>;
  readonly held: HeldQuestions;
  readonly heldCanType: Signal<boolean>;
  readonly autoLeft: Signal<Readonly<Record<string, number>>>;
  readonly offerLeft: Signal<Readonly<Record<string, number>>>;
  readonly revealSpellNames: Signal<ReadonlyMap<string, string>>;
  readonly canUndoMove: Signal<boolean>;
  readonly deathDue: Signal<Combatant[]>;
  readonly dying: Signal<Combatant[]>;
  readonly vitals: Signal<readonly VitalsVm[]>;
  readonly zoneFlow: ZoneFlow;
  readonly coverTargets: Signal<ReturnType<typeof coverTargets>>;
  readonly everyone: Signal<ReturnType<typeof everyoneStanding>>;
  readonly owed: Signal<string | null>;
  readonly waitNote: Signal<string>;
  readonly waitWhy: Signal<string>;
  readonly legendaryLeft: Signal<string>;
  readonly turnKey: Signal<string>;
  readonly idleOnTurn: Signal<string>;
  readonly joint: Signal<ReturnType<typeof jointTurn>>;
  readonly phone: Signal<boolean>;
  readonly heldCanRoll: Signal<boolean>;
  readonly initiative: CombatInitiative;
  readonly refreshed: Signal<string>;
  readonly sessionNumber: Signal<number>;
  readonly traps: Signal<TrapBoard | null>;
  readonly chat: Signal<TemplateRef<unknown> | null>;
  readonly stickyTurn: Signal<boolean>;
  readonly turnAlert: TurnAlert;
  readonly showTabs: Signal<boolean>;
  readonly tabs: Signal<readonly MineTab[]>;
  readonly tab: Signal<MineTab | null>;
  readonly tabId: WritableSignal<string>;
  readonly partAsking: WritableSignal<boolean>;
  readonly turn: TurnOptionsState;
  readonly ownMaxHp: Signal<number | null>;
  readonly opportunities: Signal<ReturnType<typeof opportunityAttacks>>;
  readonly trapNote: Signal<ReturnType<typeof trapNote>>;
  readonly ownConcentration: Signal<string>;
  readonly orderBelow: Signal<boolean>;
  readonly armorClass: Signal<number | null>;
  readonly notices: CombatNotices;
  readonly railOn: Signal<boolean>;
  readonly railTab: WritableSignal<string>;
  readonly railTabItems: Signal<readonly TabItem[]>;
  readonly moveRowOn: Signal<Combatant | null>;
  readonly jointOthers: Signal<string[] | null>;
  readonly deathNote: Signal<boolean>;
  readonly fogVision: Signal<ReturnType<FogView['vision']> | null>;
}
