import type { Combatant } from '../../../gen/meurpg/play/v1/combat_pb';
import { listNames } from './joint-turn';

/**
 * Who stands beside whom in a combat without a map (RN-25), in words. The server says who (`Combatant.beside_ids`,
 * `now_beside`, `left_ids`); these only name them, in the order of initiative the list of combatants has.
 */

/** A row lists up to this many names; past it, two and "e mais N". */
const MOST_NAMES = 3;
const SHORT_NAMES = 2;

/** The names of `ids` among the combatants, in the list's order; one the list has not is left out. */
export function namesOf(all: readonly Combatant[], ids: readonly string[]): string[] {
  const wanted = new Set(ids);
  return all.filter((c) => wanted.has(c.id)).map((c) => c.label);
}

export function shortNames(names: readonly string[]): string {
  return names.length > MOST_NAMES
    ? `${names.slice(0, SHORT_NAMES).join(', ')} e mais ${names.length - SHORT_NAMES}`
    : listNames(names);
}

export function nowBesideText(attacker: string, target: string): string {
  return `${attacker} e ${target} agora estão juntos.`;
}

/** "Orc saiu de perto de Lira e de Dorn.", or `''` when it left nobody. */
export function leftText(mover: string, names: readonly string[]): string {
  return names.length === 0
    ? ''
    : `${mover} saiu de perto ${listNames(names.map((n) => `de ${n}`))}.`;
}
