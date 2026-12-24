import { EncounterBlockedReason } from '../../../gen/meurpg/play/v1/combat_pb';

/** The refusals about the areas spells keep: what was wrong and what to do instead. */
export const ZONE_BLOCKED_TEXT: ReadonlyMap<EncounterBlockedReason, string> = new Map([
  [
    EncounterBlockedReason.ZONE_MEMBERS_CHANGED,
    'Quem está na área mudou. A lista foi atualizada: confira e salve de novo.',
  ],
]);
