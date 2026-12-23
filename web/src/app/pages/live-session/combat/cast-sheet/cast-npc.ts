import { computed, type Signal } from '@angular/core';

import { RELEASE_DONE } from '../../../../core/combat/release-text';
import { idsWhere, plainTextOf } from './cast-sheet-view';
import type { CastSheetData } from './cast-sheet-types';

/** What the cast sheet says and shows differently when the master casts for an NPC (`npcName`); a character's reads as ever. */
export function casterView(data: CastSheetData, done: Signal<boolean>) {
  const npc = data.npcName;
  return {
    /** The hidden combatants, tagged on an NPC's list; a player's list never holds them (RN-10). */
    hiddenIds: computed(() =>
      idsWhere(npc ? (data.state.encounter()?.combatants ?? []) : [], (c) => c.hidden),
    ),
    plainText: plainTextOf(data),
    /** With no map the list says the master decides who is in reach. */
    noMap: !!npc && !!data.theatre,
    /** The NPC's name, bold at the start of the subtitle until the cast is done. */
    lead: computed((): string => (done() ? '' : (npc ?? ''))),
    doneLabel: data.release ? RELEASE_DONE : npc ? 'Fechar' : 'Voltar à sua vez',
  };
}
