import type { Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import { isPlayer } from './combat-view';
import { isCreature } from './creature-names';

/** The label of the combatant when it is an NPC of the master's (not a character, not a player's creature); `''` otherwise. */
export function npcActorName(e: Encounter | null | undefined, id: string): string {
  const c = e?.combatants.find((x) => x.id === id);
  return c && !isPlayer(c) && !isCreature(c) ? c.label : '';
}
