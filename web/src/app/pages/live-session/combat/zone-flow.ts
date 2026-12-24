import { computed, signal } from '@angular/core';

import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatCalls } from '../../../core/combat/combat-calls';
import type { CombatClient } from '../../../core/combat/combat-client';
import type { CombatState } from '../../../core/combat/combat-state';
import {
  ZONE_ENDED_UNDER_EDIT,
  zoneEndError,
  zoneIsGone,
  zoneMembersError,
} from '../../../core/combat/zone-errors';
import { zoneViews } from '../../../core/combat/zones';

/** What `ZoneFlow` reads from the screen it serves. */
export interface ZoneFlowContext {
  readonly api: Pick<CombatClient, 'casts'>;
  readonly calls: Pick<CombatCalls, 'busy' | 'refreshAfter'>;
  readonly campaignId: () => string;
  readonly encounter: () => Encounter | null;
  readonly state: () => CombatState;
  readonly isMaster: () => boolean;
  /** Opens the move picker for a zone; `onClosed` runs when it closes. `false` when there is no map to pick on. */
  readonly openMove: (zoneId: string, onClosed: () => void, byCaster: boolean) => boolean;
}

/**
 * The spell zones on the combat screen: the list the panel and the map read, the master's "Encerrar zona" and the zone he asked
 * to move. The end shares the screen's one-call-at-a-time rule (`calls.busy`) but words its own refusals.
 */
export class ZoneFlow {
  /** The zone whose move picker is open ("Mover"); `null` when none is. */
  readonly moving = signal<string | null>(null);
  /** A refusal of the last end, said in the panel. */
  readonly error = signal('');

  /** The zone whose "Quem está na área" edit is open (a combat without a map); `null` when none is. */
  readonly editing = signal<string | null>(null);
  /** A refusal of the last save of that edit. */
  readonly editError = signal('');
  /** Said in the panel when the zone ended under its edit. */
  readonly gone = computed(() => (this.goneOn() === this.turn() ? ZONE_ENDED_UNDER_EDIT : ''));
  /** The turn the zone ended on: the notice goes with it. */
  private readonly goneOn = signal('');
  private readonly turn = computed(() => {
    const e = this.ctx.encounter();
    return e ? `${e.id}:${e.round}:${e.currentCombatantId}` : 'none';
  });

  readonly views = computed(() => zoneViews(this.ctx.encounter(), this.ctx.isMaster()));

  constructor(private readonly ctx: ZoneFlowContext) {}

  /** "Mover" of the card: the master's free move of a zone moved by hand; a scene without a map says so. */
  move(zoneId: string): void {
    if (this.views().find((v) => v.id === zoneId)?.canMove) {
      this.open(zoneId, false);
    }
  }

  /** The turn's row: the caster's move (the player's own, or the master's for the character he acts for). */
  moveAsCaster(zoneId: string): void {
    if (this.ctx.encounter()?.zones.find((z) => z.id === zoneId)?.moveOffered) {
      this.open(zoneId, true);
    }
  }

  /** Opens or closes the edit of who is in a zone. */
  edit(zoneId: string | null): void {
    this.editError.set('');
    this.goneOn.set('');
    this.editing.set(zoneId);
  }

  /** The zone under the edit is no longer in the list. */
  editGone(): void {
    this.edit(null);
    this.goneOn.set(this.turn());
  }

  /** `SetSpellZoneMembers`: the edit closes when it worked; a refusal keeps it open over the list as it is now. */
  async save(
    zoneId: string,
    members: readonly { combatantId: string; near: boolean }[],
    seen: readonly { combatantId: string; near: boolean }[],
  ): Promise<void> {
    const e = this.ctx.encounter();
    if (!e || this.ctx.calls.busy()) {
      return;
    }
    this.ctx.calls.busy.set(true);
    this.editError.set('');
    try {
      this.ctx
        .state()
        .apply(
          await this.ctx.api.casts.setSpellZoneMembers(
            this.ctx.campaignId(),
            e.id,
            zoneId,
            members,
            seen,
          ),
        );
      this.edit(null);
    } catch (err) {
      if (zoneIsGone(err)) {
        this.editGone();
      } else {
        // The labels are read before the refresh, which may drop the ones who left.
        this.editError.set(
          zoneMembersError(err, (ids) =>
            ids.flatMap((id) => e.combatants.find((c) => c.id === id)?.label ?? []),
          ),
        );
      }
      await this.ctx.calls.refreshAfter(err);
    } finally {
      this.ctx.calls.busy.set(false);
    }
  }

  private open(zoneId: string, byCaster: boolean): void {
    this.error.set('');
    this.moving.set(zoneId);
    const opened = this.ctx.openMove(zoneId, () => this.moving.set(null), byCaster);
    if (!opened) {
      this.moving.set(null);
      this.error.set('Esta cena não tem mapa para escolher o lugar da zona.');
    }
  }

  /** `EndSpellZone`: the combat as it is now is applied; `false` when no call was made or the server refused it. */
  async end(zoneId: string): Promise<boolean> {
    const e = this.ctx.encounter();
    if (!e || this.ctx.calls.busy()) {
      return false;
    }
    this.ctx.calls.busy.set(true);
    this.error.set('');
    try {
      this.ctx
        .state()
        .apply(await this.ctx.api.casts.endSpellZone(this.ctx.campaignId(), e.id, zoneId));
      return true;
    } catch (err) {
      this.error.set(zoneEndError(err));
      await this.ctx.calls.refreshAfter(err);
      return false;
    } finally {
      this.ctx.calls.busy.set(false);
    }
  }
}
