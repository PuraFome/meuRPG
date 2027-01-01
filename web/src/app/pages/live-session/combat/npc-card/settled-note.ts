import { linkedSignal, type WritableSignal } from '@angular/core';

import type { Encounter, PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';

/**
 * A note about a damage just settled ("Dano de 5 aplicado…", the concentration reminder), empty until it is set. It belongs
 * to its turn and, given the damages on screen, to them: one that was not there ends it.
 */
export function settledNote(
  encounter: () => Encounter,
  pendings: () => readonly PendingDamage[] = () => [],
): WritableSignal<string> {
  return linkedSignal<{ turn: string; ids: readonly string[] }, string>({
    source: () => ({
      turn: `${encounter().round}:${encounter().currentCombatantId}`,
      ids: pendings().map((p) => p.id),
    }),
    computation: (now, before) =>
      before?.source.turn === now.turn && now.ids.every((id) => before.source.ids.includes(id))
        ? before.value
        : '',
  });
}
