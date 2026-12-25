/**
 * The master's legendary attack without a map: the creature is not the one the screen reads the options of, so its sheet
 * reads them itself on each new revision while it is open.
 */

import { effect, inject, untracked } from '@angular/core';

import { CombatClient } from '../../../../core/combat/combat-client';
import { RevisionRead } from '../../../../core/combat/revision-read';
import type { AttackSheetData } from './attack-sheet-types';

/** `data` with its live list fed by these reads; any other sheet keeps its own. Call it in an injection context. */
export function followLegendary(data: AttackSheetData): AttackSheetData {
  if (!data.legendary || !data.distances?.length) {
    return data;
  }
  const api = inject(CombatClient);
  const read = new RevisionRead(() =>
    api.moves.turnOptions(data.campaignId, data.encounterId, data.attackerId),
  );
  effect(() => {
    const revision = data.state.encounter()?.revision ?? 0;
    untracked(() => void read.at(revision));
  });
  return {
    ...data,
    live: () => read.value()?.attackTargets.find((t) => t.attackKey === data.attack.key),
  };
}
