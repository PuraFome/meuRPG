import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { lastArea } from '../../../../core/combat/hidden-reveal';
import { zoneViews } from '../../../../core/combat/zones';
import { AreaOverlay } from '../../../../shared/area-picker/area-overlay';
import { ZoneLayer } from '../../../../shared/combat-map/zone-layer/zone-layer';

/** What the spells have on the map, as the fight's card draws it for the same viewer: the zones, and for the master the area
 * of the last spell. It goes inside the map. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-spell-areas',
  imports: [AreaOverlay, ZoneLayer],
  host: { style: 'display: contents' },
  template: `
    @if (zones().length) {
      <app-zone-layer [columns]="encounter().gridColumns" [rows]="encounter().gridRows" [zones]="zones()" />
    }
    @if (lastArea(); as area) {
      <app-area-overlay [columns]="encounter().gridColumns" [rows]="encounter().gridRows" [squares]="area.squares" [origin]="area.origin" />
    }
  `,
})
export class SpellAreas {
  readonly encounter = input.required<Encounter>();
  readonly isMaster = input(false);
  readonly zones = computed(() => zoneViews(this.encounter(), this.isMaster()));
  readonly lastArea = computed(() => (this.isMaster() ? lastArea(this.encounter()) : null));
}
