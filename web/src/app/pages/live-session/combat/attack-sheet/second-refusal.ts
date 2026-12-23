import { Code, ConnectError } from '@connectrpc/connect';

import type { CombatClient } from '../../../../core/combat/combat-client';
import type { AttackState } from './attack-state';

/** The one "not found" of a roll with a second creature: it left the list between the choice and the roll. */
export function secondLeft(err: unknown): boolean {
  return ConnectError.from(err, Code.Unavailable).code === Code.NotFound;
}

export const SECOND_LEFT =
  'Essa criatura não está mais na lista. Nada foi rolado. Escolha de novo quem mais é atingido.';

/** Nothing was rolled: says so and reads the damage again, with the list as it is now. */
export async function readSecondAgain(s: AttackState, api: CombatClient): Promise<void> {
  const { data } = s;
  const waiting = s.pending();
  s.error.set(SECOND_LEFT);
  try {
    const res = await api.moves.turnOptions(data.campaignId, data.encounterId, data.attackerId);
    const now = res.pendingDamages.find((p) => p.id === waiting?.id);
    if (now) {
      s.pending.set(now);
    }
  } catch {
    // The sheet keeps what it shows; a new roll says it again.
  }
}
