import { type Signal, type WritableSignal, computed } from '@angular/core';

import type { Combatant, Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import type { CombatState } from '../../../../core/combat/combat-state';
import { cannotAct } from '../../../../core/combat/conditions';
import { standUpRow } from '../../../../core/combat/stand-up';

/** "Levantar-se" of a prone card (half the speed; the master may for anyone on turn). An incapacitated one is not offered it: Riso
 * Histérico keeps it prone. */
export class NpcStandUp {
  readonly row: Signal<ReturnType<typeof standUpRow> | null>;

  constructor(
    private readonly from: {
      readonly api: CombatClient;
      readonly campaignId: () => string;
      readonly encounter: () => Encounter;
      readonly subject: () => Combatant;
      readonly state: () => CombatState;
      readonly busy: WritableSignal<boolean>;
      readonly turnBusy: () => boolean;
      readonly error: WritableSignal<string>;
    },
  ) {
    this.row = computed(() => (cannotAct(from.subject()) ? null : standUpRow(from.subject())));
  }

  async stand(): Promise<void> {
    const { busy, error } = this.from;
    if (busy() || this.from.turnBusy()) {
      return;
    }
    busy.set(true);
    error.set('');
    try {
      this.from
        .state()
        .apply(
          await this.from.api.moves.standUp(
            this.from.campaignId(),
            this.from.encounter().id,
            this.from.subject().id,
          ),
        );
    } catch (err) {
      error.set(combatErrorMessage(err, 'levantar'));
    } finally {
      busy.set(false);
    }
  }
}
