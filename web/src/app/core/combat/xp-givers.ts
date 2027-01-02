import { type Combatant, CombatantSide } from '../../../gen/meurpg/play/v1/combat_pb';
import { isPlayer } from './combat-view';
import { isCreature } from './creature-names';

/** An enemy of the party: an NPC, not a character's creature, that was not on the party's side when the fight ended. */
export function isEnemy(c: Combatant): boolean {
  return !isPlayer(c) && !isCreature(c) && c.side !== CombatantSide.PARTY;
}

/** Who gives XP (RN-09): an enemy that was defeated. */
export function givesXp(c: Combatant): boolean {
  return c.defeated && isEnemy(c);
}
