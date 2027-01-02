import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CLOSED_DOOR_HINT, closedDoorBeside } from '../../../../core/combat/closed-door';
import { heldSquares } from '../../../../core/combat/space';
import type { MapLayers } from '../../../../core/maps/layers';
import { isMasterWait } from '../../../../core/combat/reactions';
import { moveLine } from '../../../../core/combat/move-line';

/**
 * The movement row under the map (C4-03, C6-07): the walker and "Restam 9,0 m · 6 quadrados" with its bar.
 * Where the token is dragged on the map, the row says "arraste o seu token no mapa" and has no bar.
 * While an answer is awaited (`locked`), the row says why, except for the master's wait, which is said once (`MASTER_WAIT_NOTE_ID`).
 * "Mover" is not here: it is the first row of "O que você pode fazer" (`ActionGroups`) at every width.
 */
@Component({
  selector: 'app-move-row',
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <mat-icon class="row__icon" aria-hidden="true">directions_walk</mat-icon>
    <div class="row__text" role="status">
      @if (reading()) {
        <span class="row__line">Lendo as suas opções…</span>
      } @else {
        <span class="row__line"
          ><b>{{ line().lead }}</b
          >@if (line().rest) { · {{ line().rest }} }@if (drag() && !surprised()) { · arraste o seu token no mapa }</span
        >
        @if (!drag()) {
          <span class="row__bar" aria-hidden="true"><span class="row__fill" [style.width.%]="line().percent"></span></span>
        }
      }
      @if (door()) {
        <span class="row__why"><mat-icon aria-hidden="true">door_front</mat-icon>{{ hint }}</span>
      }
      @if (locked() && !masterWait()) {
        <span class="row__why"><mat-icon aria-hidden="true">block</mat-icon>{{ locked() }}</span>
      }
    </div>
  `,
  styleUrl: './move-row.scss',
})
export class MoveRow {
  readonly own = input.required<Combatant>();
  readonly grappled = input(false);
  readonly surprised = input(false);
  /** Why nothing can be done now ("Esperando a reação do mestre"); `''` when free. */
  readonly locked = input('');
  /** The token can be dragged on the map: the row says so, and has no bar. */
  readonly drag = input(false);
  /** The turn's options are on the way: what is left is not said yet (a grappled creature has no movement). */
  readonly reading = input(false);
  /** The map's layers as this player knows them. */
  readonly layers = input<MapLayers | null>(null);

  protected readonly line = computed(() => moveLine(this.own(), this.grappled(), this.surprised()));
  protected readonly hint = CLOSED_DOOR_HINT;
  /** A closed door beside the token, with movement to walk to it. */
  protected readonly door = computed(
    () =>
      !this.reading() &&
      this.line().canMove &&
      closedDoorBeside(this.layers(), this.own().placed ? heldSquares(this.own()) : []),
  );
  /** The wait is the master's: it is said once (`MASTER_WAIT_NOTE_ID`), so the row does not say it. */
  protected readonly masterWait = computed(() => isMasterWait(this.locked()));
}
