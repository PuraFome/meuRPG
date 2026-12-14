import { NgTemplateOutlet } from '@angular/common';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { CheckRow } from '../../../shared/form-fields/check-row';
import { RailPanel, SessionRail } from '../../../shared/session-rail/session-rail';
import { HitRiderCard } from './hit-rider/hit-rider-card';
import { RageQuestion } from './rage-end/rage-question';
import { InspirationCard } from './inspiration-card/inspiration-card';
import { SurpriseCard } from './surprise-card/surprise-card';
import { CombatLogPanel } from './combat-log/combat-log-panel';
import { CombatBar } from './combat-bar/combat-bar';
import { SunSwitch } from './combat-bar/sun-switch';
import { NextTurn } from './combat-bar/next-turn';
import { CombatMapCard } from './combat-map-card/combat-map-card';
import { CombatSummary } from './combat-summary/combat-summary';
import { InitiativeSetup } from './initiative-setup/initiative-setup';
import { InitiativeSide } from './initiative-side/initiative-side';
import { MovePage } from './move-page/move-page';
import { MoveRow } from './move-row/move-row';
import { CombatMasterNpc } from './combat-master-npc';
import { CombatMasterMap } from './combat-master-map';
import { CombatMore } from './combat-more';
import { CombatMasterTurn } from './combat-master-turn';
import { CombatOrderBlock } from './combat-order-block';
import { PlayerInitiative } from './player-initiative/player-initiative';
import { CreatureBar } from './creature-turn/creature-bar';
import { CreatureHero } from './creature-turn/creature-hero';
import { MineTabs } from './mine-tabs/mine-tabs';
import { TrapDamages } from '../traps/trap-damages/trap-damages';
import { OrderColumn } from './turn-panel/order-column';
import { OrderStrip } from './turn-panel/order-strip';
import { TargetBar } from './target-mode/target-bar';
import { TurnBar } from './turn-panel/turn-bar';
import { TurnPanel } from './turn-panel/turn-panel';
import { CoverPanel } from './theatre/cover-panel';
import { NoMapPanel, TheatreReaction } from './theatre/no-map-panel';
import { ZonesPanel } from './zones-panel/zones-panel';
import { Fold } from '../../../shared/fold/fold';
import { TabList } from '../../../shared/tab-list/tab-list';
import { MapTab } from './map-tabs/map-tab';

/** The components, directives and pipes the combat screen's template uses. */
export const COMBAT_VIEW_IMPORTS = [
  TargetBar,
  Fold,
  MapTab,
  RailPanel,
  SessionRail,
  TabList,
  CheckRow,
  CreatureBar,
  CreatureHero,
  RageQuestion,
  HitRiderCard,
  InspirationCard,
  CombatBar,
  SunSwitch,
  CombatLogPanel,
  CombatMapCard,
  CombatSummary,
  CoverPanel,
  InitiativeSetup,
  InitiativeSide,
  MatButtonModule,
  MatIconModule,
  MineTabs,
  MovePage,
  MoveRow,
  NextTurn,
  NgTemplateOutlet,
  NoMapPanel,
  CombatMasterNpc,
  CombatMasterMap,
  CombatMore,
  CombatMasterTurn,
  OrderColumn,
  OrderStrip,
  CombatOrderBlock,
  PlayerInitiative,
  TheatreReaction,
  SurpriseCard,
  TurnBar,
  TrapDamages,
  TurnPanel,
  ZonesPanel,
];
