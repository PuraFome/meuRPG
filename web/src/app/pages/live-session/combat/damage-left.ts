import { type Signal, computed, effect, inject, signal, untracked } from '@angular/core';

import { PendingDamageStatus } from '../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../core/combat/combat-client';
import { awaitsRoll } from '../../../core/combat/combat-derived';
import type { CombatState } from '../../../core/combat/combat-state';
import { playsTurn } from '../../../core/combat/joint-turn';

/** The sheet whose damage is asked about: who attacked, and the damages it still owes a roll for. */
export interface OwedBy {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly actorId: string;
  readonly state: Pick<CombatState, 'encounter'>;
  readonly ids: () => readonly string[];
}

/**
 * Whether none of those damages waits for the attacker any more: the master rolled, applied or discarded them. A player's
 * combat carries no damage, so once their turn has passed the attacker's are read again on each change of it, while the
 * attacker is still in the fight. Call it in the sheet's injection context.
 */
export function damageLeft(owed: OwedBy): Signal<boolean> {
  const api = inject(CombatClient);
  const gone = signal('');
  const read = async (ids: string) => {
    try {
      const res = await api.moves.turnOptions(owed.campaignId, owed.encounterId, owed.actorId);
      const waits = res.pendingDamages.some(
        (p) =>
          ids.split(' ').includes(p.id) &&
          (awaitsRoll(p) || p.status === PendingDamageStatus.AWAITING_REACTION),
      );
      gone.set(waits ? '' : ids);
    } catch {
      // The next change of the combat asks again.
    }
  };
  effect(() => {
    const e = owed.state.encounter();
    const ids = owed.ids().join(' ');
    // The server knows no combatant who left the fight, so nothing of theirs is known to be gone.
    if (ids && e && !playsTurn(e) && e.combatants.some((c) => c.id === owed.actorId)) {
      untracked(() => void read(ids));
    }
  });
  return computed(() => !!gone() && gone() === owed.ids().join(' '));
}
