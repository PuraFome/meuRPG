import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import type { SpellZone } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { MasterRows } from '../../../../core/combat/master-warns';
import { zoneMoveRows } from '../../../../core/combat/zone-move-row';
import { ActionRow } from './action-row';

/** The rows that move the areas a combatant keeps on the map (RN-37), one for each the server offers now. */
@Component({
  selector: 'app-zone-move-rows',
  imports: [ActionRow],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @for (z of rows(); track z.zoneId) {
      <app-action-row
        class="groups__zone"
        [name]="z.name"
        [economy]="z.economy"
        [detail]="z.detail"
        [button]="z.button"
        [buttonLabel]="z.name"
        [off]="!z.enabled || !!locked()"
        [warned]="past.row(z)"
        [reason]="locked() || z.why"
        [busy]="busy()"
        (press)="move.emit(z.zoneId)"
      />
    }
  `,
  // No box of its own: with no row it leaves no gap in the panel, and a row keeps to its own 12px above the tabs.
  styles: `
    :host {
      display: contents;
    }

    .groups__zone {
      margin: calc(var(--mr-space-3) * -1) 12px;
    }
  `,
})
export class ZoneMoveRows {
  readonly zones = input.required<readonly SpellZone[]>();
  readonly casterId = input.required<string>();
  /** Without a map there is no picker yet. */
  readonly theatre = input(false);
  /** What the table waits for; empty for nothing. */
  readonly locked = input('');
  readonly busy = input(false);
  readonly master = input(false);
  /** The row's button: the zone's id. */
  readonly move = output<string>();

  protected readonly rows = computed(() =>
    this.theatre() ? [] : zoneMoveRows(this.zones(), this.casterId()),
  );
  protected readonly past = new MasterRows(this.master, this.locked);
}
