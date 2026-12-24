import type { Combatant, Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import { ownerOf } from './creature-names';

/**
 * Whose turn stands for a combatant (#874): a creature that acts with its owner's bonus action has no initiative and no
 * turn, so it goes with its owner; anyone else stands for itself. Wherever the page reads whose turn it is, it asks here.
 */
export function turnHolder(e: Encounter, c: Combatant): Combatant {
  return (c.actsOnOwnerBonus ? ownerOf(e, c) : null) ?? c;
}

/** The commanded creatures still in the fight whose turn this combatant's stands for. */
export function commandedOf(e: Encounter, owner: Combatant): Combatant[] {
  return e.combatants.filter(
    (c) => c.actsOnOwnerBonus && !c.defeated && c !== owner && turnHolder(e, c).id === owner.id,
  );
}
