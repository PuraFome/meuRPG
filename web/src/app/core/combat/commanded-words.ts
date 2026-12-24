import {
  type Combatant,
  type Encounter,
  EncounterBlockedReason,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { encounterBlocked } from './combat-errors';
import { actedReason, onCreature, theCreature } from './commanded';
import { ownerOf } from './creature-names';

/**
 * What was spent and what is left, said of a commanded creature (#874): its order spends the owner's bonus action once,
 * and its own action and movement are never called the reader's. Pure functions.
 */

/** "O Canhão" for a commanded creature, the one a sentence about its movement is about; `''` for anyone else. */
export const creatureSubject = (
  c: Partial<Pick<Combatant, 'actsOnOwnerBonus' | 'label'>> | null | undefined,
): string => (c?.actsOnOwnerBonus ? theCreature(c as Combatant) : '');

/** What an attack of a commanded creature spends, as it stood when its sheet opened. */
export interface OrderSpend {
  readonly creature: Combatant;
  /** The owner's name for the master; `''` on the owner's page. */
  readonly owner: string;
  /** This attack is what spends the owner's bonus action, or did. */
  readonly first: boolean;
}

/**
 * `reopened` is a sheet read again after its roll (the damage, a held roll): the creature has its order by then, and the
 * bonus action went to it.
 */
export function orderSpendOf(
  e: Encounter,
  c: Combatant,
  master: boolean,
  reopened: boolean,
): OrderSpend | undefined {
  if (!c.actsOnOwnerBonus) {
    return undefined;
  }
  const owner = ownerOf(e, c);
  return {
    creature: c,
    owner: master ? (owner?.label ?? 'quem comanda') : '',
    first: reopened || (!c.commanded && !owner?.bonusActionUsed),
  };
}

/** The word of the sheet's kicker line. */
export const orderKicker = (s: OrderSpend): string => (s.first ? 'Ação bônus' : 'Sem novo custo');

/** The sentence once the attack is made; `attacksLeft` counts this one. */
export function orderSpentText(s: OrderSpend, attacksLeft = 1, attacksPerAction = 1): string {
  const bonus = s.owner ? `A ação bônus de ${s.owner}` : 'Sua ação bônus';
  const spent = s.first
    ? `${bonus} foi gasta ${onCreature(s.creature)}.`
    : `${theCreature(s.creature)} já tinha recebido a ordem: nada mais foi gasto.`;
  const left = attacksLeft - 1;
  if (attacksPerAction <= 1 || left <= 0) {
    return spent;
  }
  const attacks = left === 1 ? 'ataque' : 'ataques';
  return `${spent} ${theCreature(s.creature)} ainda tem ${left} ${attacks} nesta ação.`;
}

/** The server's refusal of a creature whose action is spent, said of the creature; `''` for any other. */
export function actedRefusal(err: unknown, creature: Combatant | undefined): string {
  return creature?.actsOnOwnerBonus &&
    encounterBlocked(err)?.reason === EncounterBlockedReason.ACTION_USED
    ? actedReason(creature, false)
    : '';
}
