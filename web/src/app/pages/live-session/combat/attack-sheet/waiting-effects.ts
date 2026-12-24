import type { CombatState } from '../../../../core/combat/combat-state';
import { leftToDecide } from '../../../../core/combat/feature-rider-text';
import { waitingHitLines } from '../../../../core/effects/hit-effect-text';

/** One line with the hourglass on the sheet's last step; `lead` is said in bold before the text. */
export interface WaitingLine {
  readonly lead: string;
  readonly text: string;
  readonly testid: string;
}

/**
 * What still waits, in the order of the sheet: the second creature's damage for the master (`second`), after a miss the
 * attacker's own hit effects (#577), and the pushes, pulls and lasting effects of the attacker's hits that no one has
 * answered (#869).
 */
export function waitingLinesOf(
  second: readonly string[],
  { state, attackerId }: { readonly state: CombatState; readonly attackerId: string },
  hit: boolean | undefined,
): readonly WaitingLine[] {
  const encounter = state.encounter();
  const attacker = encounter?.combatants.find((c) => c.id === attackerId);
  const effects = hit === false && attacker ? waitingHitLines(attacker) : [];
  const lines = [...second, ...effects].map((text) => ({ lead: '', text, testid: 'hit-waiting' }));
  const left = leftToDecide(encounter, attackerId);
  return left
    ? [...lines, { lead: 'Falta decidir:', text: ` ${left}.`, testid: 'rider-left' }]
    : lines;
}
