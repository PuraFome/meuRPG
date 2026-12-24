import type { CastingClient } from '../../../core/casting/casting-client';
import type { CombatState } from '../../../core/combat/combat-state';

/** Where the concentration lives, which decides what the line's button does. */
export type ConcentrationTarget =
  | {
      /** A save in the running combat: a player's character rolls it, the master's creature is rolled at once. */
      readonly mode: 'character' | 'creature';
      readonly campaignId: string;
      readonly encounterId: string;
      readonly combatantId: string;
      /** The `damage` of `AskConcentrationSave` (see `askDamage`). */
      readonly damage: number;
      /** The combat on screen: it reads the answer, and says when the concentration is over. */
      readonly state: CombatState;
    }
  | {
      /** A spell cast outside a combat: the table rolls and the master says it was lost. */
      readonly mode: 'outside';
      readonly campaignId: string;
      readonly castId: string;
    };

/** What the line says and does. */
export interface ConcentrationLineData {
  readonly name: string;
  readonly spell: string;
  readonly dc: number;
  readonly target: ConcentrationTarget;
}

/** What `AskConcentrationSave` takes at most. */
const MAX_ASK_DAMAGE = 9999;

/**
 * The damage to ask the save with, so that the server works out the same DC the correction answered: the hit points
 * really lost, or, when they give another DC (a retry, a pool the page does not see), twice the DC.
 */
export function askDamage(lost: number, dc: number): number {
  return lost >= 1 && Math.max(10, Math.floor(lost / 2)) === dc
    ? Math.min(lost, MAX_ASK_DAMAGE)
    : Math.min(dc * 2, MAX_ASK_DAMAGE);
}

/** The name of the spell of a cast outside a combat; the save is already made, so a failed read never stops the line. */
export async function castSpellName(
  casting: CastingClient,
  campaignId: string,
  castId: string,
): Promise<string> {
  try {
    const res = await casting.list(campaignId);
    return res.active.find((c) => c.id === castId)?.spellNamePt || 'uma magia';
  } catch {
    return 'uma magia';
  }
}
