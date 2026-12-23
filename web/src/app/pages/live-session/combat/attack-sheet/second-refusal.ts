import { Code, ConnectError } from '@connectrpc/connect';

import type { CombatClient } from '../../../../core/combat/combat-client';
import type { PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { AttackState } from './attack-state';

/** The one "not found" of a roll with a second creature: it left the list between the choice and the roll. */
export function secondLeft(err: unknown): boolean {
  return ConnectError.from(err, Code.Unavailable).code === Code.NotFound;
}

export const SECOND_LEFT =
  'Essa criatura não está mais na lista. Nada foi rolado. Escolha de novo quem mais é atingido.';

/** The damage as it is now, when the creature picked is no longer on its list; `null` when the refusal was about
 * something else. The server says both as "not found", so the list itself is what tells them apart. */
export async function secondGone(
  api: CombatClient,
  where: { campaignId: string; encounterId: string; attackerId: string },
  pendingId: string,
  targetId: string,
  err: unknown,
): Promise<PendingDamage | null> {
  if (!secondLeft(err)) {
    return null;
  }
  try {
    const { campaignId, encounterId, attackerId } = where;
    const res = await api.moves.turnOptions(campaignId, encounterId, attackerId);
    const now = res.pendingDamages.find((p) => p.id === pendingId);
    return now && !now.secondCreatures.some((c) => c.combatantId === targetId) ? now : null;
  } catch {
    return null;
  }
}

/** Nothing was rolled: says so and takes the list as it is now, the marks and the typed sums kept; any other refusal
 * keeps its own words (`otherwise`). */
export async function refuseSecond(
  s: AttackState,
  api: CombatClient,
  targetId: string,
  err: unknown,
  otherwise: () => void,
): Promise<void> {
  const waiting = s.pending();
  const now = waiting && (await secondGone(api, s.data, waiting.id, targetId, err));
  if (!waiting || !now) {
    otherwise();
    return;
  }
  s.error.set(SECOND_LEFT);
  s.pending.set({ ...now, parts: waiting.parts });
}
