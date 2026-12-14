import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { CombatMapCard } from './combat-map-card/combat-map-card';
import type { CombatViewReads } from './combat-view-reads';

/** The master's map of a running combat (the middle column, or the phone's "Mapa" tab), with the NPCs that have no square. */
@Component({
  selector: 'app-combat-master-map',
  imports: [CombatMapCard, MatButtonModule, MatIconModule],
  templateUrl: './combat-master-map.html',
  styleUrl: './combat-master-map.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatMasterMap {
  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'image'
        | 'mapName'
        | 'layers'
        | 'moves'
        | 'offerMarks'
        | 'offers'
        | 'targeting'
        | 'acting'
        | 'sunPainting'
        | 'sunFlow'
        | 'state'
        | 'unplaced'
        | 'sheets'
      >
    >();
  readonly encounter = input.required<Encounter>();

  readonly place = output<string>();
}
