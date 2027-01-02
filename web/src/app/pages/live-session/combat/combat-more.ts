import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, input, type TemplateRef } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { Fold } from '../../../shared/fold/fold';
import { EffectsPanel } from '../effects/effects-panel';
import { CombatLogPanel } from './combat-log/combat-log-panel';
import type { CombatViewReads } from './combat-view-reads';
import type { MasterLayout } from './master-layout';

/** The slots of the panels the page projects into "Mais do combate" (fog, traps, treasure, puzzles), each a template the view keeps. */
export interface CombatMapTabs {
  readonly fog: TemplateRef<unknown>;
  readonly traps: TemplateRef<unknown>;
  readonly treasure: TemplateRef<unknown>;
  readonly puzzles: TemplateRef<unknown>;
}

/** What `CombatMore` reads of the view and the actions it calls. */
export type CombatMoreReads = Pick<
  CombatViewReads,
  'campaignId' | 'counted' | 'legendary' | 'log' | 'sheets' | 'state' | 'vitals'
>;

/** "Mais do combate": one fold per panel under the "Turno" content: "Registro", "Efeitos" and what the page projects. */
@Component({
  selector: 'app-combat-more',
  imports: [Fold, CombatLogPanel, EffectsPanel, MatIconModule, NgTemplateOutlet],
  templateUrl: './combat-more.html',
  styleUrl: './combat-more.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatMore {
  readonly reads = input.required<CombatMoreReads>();
  readonly encounter = input.required<Encounter>();
  readonly layout = input.required<MasterLayout>();
  /** The title "Mais do combate" shows in the rail, not inside the phone's "Mais" fold. */
  readonly heading = input.required<boolean>();
  readonly mapTabs = input.required<CombatMapTabs>();
}
