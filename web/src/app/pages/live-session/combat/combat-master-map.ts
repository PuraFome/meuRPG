import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { CombatMapCard } from './combat-map-card/combat-map-card';
import type { CombatViewReads } from './combat-view-reads';
import type { MasterLayout } from './master-layout';
import { UnplacedNotice } from './unplaced/unplaced-notice';

/** What `CombatMasterMap` reads of the view and the actions it calls. */
export type CombatMasterMapReads = Pick<
  CombatViewReads,
  | 'acting'
  | 'busy'
  | 'image'
  | 'layers'
  | 'mapAim'
  | 'mapName'
  | 'moves'
  | 'noRoom'
  | 'onBattlePoint'
  | 'offerMarks'
  | 'offers'
  | 'place'
  | 'sheets'
  | 'state'
  | 'sunFlow'
  | 'sunPainting'
  | 'targeting'
  | 'unplaced'
>;

/** The master's map of a running combat (the middle column, or the phone's "Mapa" tab), with the NPCs that have no square. */
@Component({
  selector: 'app-combat-master-map',
  imports: [CombatMapCard, UnplacedNotice],
  templateUrl: './combat-master-map.html',
  styleUrl: './combat-master-map.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatMasterMap {
  readonly reads = input.required<CombatMasterMapReads>();
  readonly encounter = input.required<Encounter>();
  readonly layout = input<MasterLayout | null>(null);
  /** "Ver mapa" under 1024 px: the map is over "Turno", whole, with its switches under it. */
  readonly split = input(false);
}
