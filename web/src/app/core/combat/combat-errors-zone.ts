import { EncounterBlockedReason } from '../../../gen/meurpg/play/v1/combat_pb';

/** The refusals about the areas of spells: what was wrong and what to do instead. */
export const ZONE_BLOCKED_TEXT: ReadonlyMap<EncounterBlockedReason, string> = new Map([
  [
    EncounterBlockedReason.ZONE_MEMBERS_CHANGED,
    'Quem está na área mudou. A lista foi atualizada: confira e salve de novo.',
  ],
  // The turn waits for the master's answer about hidden creatures an area hit: a player reads the same words as any wait
  // for the master, never why (RN-10). The master's own screen says what it waits for, so this refusal is never news to him.
  [EncounterBlockedReason.HIDDEN_REVEAL_PENDING, 'Esperando o mestre.'],
]);
