import { signal } from '@angular/core';

import type { Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import { leftText, namesOf } from './beside';

const turnKeyOf = (e: Encounter) => `${e.round}:${e.currentCombatantId}`;

interface Said {
  readonly id: string;
  readonly turn: string;
  readonly left: readonly string[];
  readonly text: string;
}

/**
 * "Orc saiu de perto de Lira.": the sentence of the last movement spent without a map that left somebody (RN-25). It lasts
 * the turn it was said in, and goes for good once the mark is back (the master's undo, a new attack): it would then say
 * the opposite of the panel.
 */
export class MovedAway {
  private readonly said = signal<Said | null>(null);

  note(e: Encounter, moverId: string, leftIds: readonly string[]): void {
    const mover = e.combatants.find((c) => c.id === moverId);
    const text = leftText(mover?.label ?? '', namesOf(e.combatants, leftIds));
    this.said.set(text ? { id: moverId, turn: turnKeyOf(e), left: leftIds, text } : null);
  }

  /** A fresh copy of the combat was applied. */
  follow(e: Encounter | null): void {
    const said = this.said();
    const mover = said && e?.combatants.find((c) => c.id === said.id);
    if (said && mover?.besideIds.some((id) => said.left.includes(id))) {
      this.said.set(null);
    }
  }

  text(e: Encounter | null, moverId: string): string {
    const said = this.said();
    return said && e && said.id === moverId && said.turn === turnKeyOf(e) ? said.text : '';
  }
}
