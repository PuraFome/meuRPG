import { linkedSignal, type WritableSignal } from '@angular/core';

import { EncounterBlockedReason } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { encounterBlocked } from '../../../../core/combat/combat-errors';

/**
 * "Colocar no mapa": the server picks each square, by the rule that places the NPCs when the combat begins. One call each, in
 * order. One with no free square is noted and the next is tried; any other refusal stops there.
 */
export class Placing {
  /** Whom the last one found no free square for, while they are still off the map. */
  readonly noRoom: WritableSignal<ReadonlySet<string>>;

  /** `send` makes one combatant's call, and says whether the combat took it (`CombatCalls.run`). */
  constructor(
    private readonly send: (id: string, words: (err: unknown) => string) => Promise<boolean>,
    off: () => readonly { readonly id: string }[],
  ) {
    this.noRoom = linkedSignal<readonly { readonly id: string }[], ReadonlySet<string>>({
      source: off,
      computation: (now, was) => new Set(now.map((c) => c.id).filter((id) => was?.value.has(id))),
    });
  }

  async place(ids: readonly string[]): Promise<void> {
    const noRoom = new Set<string>();
    this.noRoom.set(new Set());
    for (const id of ids) {
      let full = false;
      const ok = await this.send(id, (err) => {
        full = encounterBlocked(err)?.reason === EncounterBlockedReason.NO_FREE_SQUARE;
        return '';
      });
      if (full) {
        noRoom.add(id);
      } else if (!ok) {
        break;
      }
    }
    this.noRoom.set(noRoom);
  }
}
