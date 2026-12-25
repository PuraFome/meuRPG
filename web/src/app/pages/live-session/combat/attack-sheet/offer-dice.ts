import type { CombatClient } from '../../../../core/combat/combat-client';
import { d20Count } from '../../../../core/combat/roll-mode';
import type { AttackState } from './attack-state';

/**
 * The roll of an opportunity attack was refused for the number of d20: the mode is no longer the one the offer said. The
 * fight is read again, so the sheet asks the dice the offer says now, with what was typed kept. `false` when the fight
 * could not be read or does not say that number: the refusal keeps its own words.
 */
export async function askOfferDice(
  s: AttackState,
  api: Pick<CombatClient, 'turn'>,
  count: 1 | 2,
  ask: (count: 1 | 2) => string,
): Promise<boolean> {
  const { campaignId, state, opportunity, attack } = s.data;
  const fresh = await api.turn.get(campaignId).catch(() => null);
  const offered = fresh?.opportunityOffers
    .find((o) => o.id === opportunity?.offerId)
    ?.attacks.find((a) => a.key === attack.key);
  if (!fresh || !offered || d20Count(offered.rollMode) !== count) {
    return false;
  }
  // `ask` reads what is typed before the new fields are drawn.
  s.error.set(ask(count));
  state.apply(fresh);
  return true;
}
