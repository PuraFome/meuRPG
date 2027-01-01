import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type Pool, combatPool } from '../../../../core/combat/form-pool';

/** What a row draws of the hit points: the pool, and "+8 temp." apart from it while there are temporary ones (the master's). */
export function rowPool(c: Combatant): (Pool & { readonly temporary: string }) | null {
  const pool = combatPool(c);
  return (
    pool && {
      ...pool,
      temporary: c.hitPointsTemporary ? `+${c.hitPointsTemporary} temp.` : '',
    }
  );
}

/** The hit points a row's head says in words: "17 de 23 PV, 8 temporários". */
export function saidHitPoints(c: Combatant): string {
  const pool = combatPool(c);
  const temporary = c.hitPointsTemporary ? `, ${c.hitPointsTemporary} temporários` : '';
  return pool ? `${pool.current} de ${pool.max} PV${temporary}` : '';
}
