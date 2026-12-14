import { NgTemplateOutlet } from '@angular/common';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { CheckRow } from '../../../shared/form-fields/check-row';
import { RailPanel, SessionRail } from '../../../shared/session-rail/session-rail';
import { InspirationCard } from './inspiration-card/inspiration-card';
import { CombatLogPanel } from './combat-log/combat-log-panel';
import { CombatMapCard } from './combat-map-card/combat-map-card';
import { CombatSummary } from './combat-summary/combat-summary';
import { MovePage } from './move-page/move-page';
import { MoveRow } from './move-row/move-row';
import { CombatMasterPage } from './combat-master-page';
import { CombatActions } from './combat-actions';
import { CombatPlayerTurn } from './combat-player-turn';
import { PlayerInitiative } from './player-initiative/player-initiative';
import { CreatureBar } from './creature-turn/creature-bar';
import { OrderColumn } from './turn-panel/order-column';
import { OrderStrip } from './turn-panel/order-strip';
import { TurnBar } from './turn-panel/turn-bar';
import { NoMapPanel, TheatreReaction } from './theatre/no-map-panel';
import { TargetBar } from './target-mode/target-bar';
import { ZonesPanel } from './zones-panel/zones-panel';
import { MapTab } from './map-tabs/map-tab';

/** The components, directives and pipes the combat screen's template uses. */
export const COMBAT_VIEW_IMPORTS = [
  MapTab,
  RailPanel,
  SessionRail,
  CheckRow,
  CreatureBar,
  InspirationCard,
  CombatLogPanel,
  CombatMapCard,
  CombatSummary,
  MatButtonModule,
  MatIconModule,
  MovePage,
  MoveRow,
  NgTemplateOutlet,
  NoMapPanel,
  CombatMasterPage,
  CombatActions,
  CombatPlayerTurn,
  OrderColumn,
  OrderStrip,
  PlayerInitiative,
  TheatreReaction,
  TurnBar,
  TargetBar,
  ZonesPanel,
];
