import type { ActionOption } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { reasonText } from '../../../../core/combat/combat-options';
import { grappledWord } from '../../../../core/combat/contest-view';
import { SURPRISED_UNAVAILABLE } from '../../../../core/combat/surprise';
import { moveLine } from '../../../../core/combat/move-line';
import { tight } from '../../../../core/format/text';
import { metersFixed, reachSquares, squaresText } from '../../../../core/units';
import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type EconomyShape, economyShapes } from '../../../../shared/economy-shapes/economy-shapes';

/** What the first row of "Ações" reads: the shapes (with the metres left as the walker) and whether "Mover" may be offered. */
export function turnLineOf(
  own: Combatant,
  o: {
    readonly grappled: boolean;
    readonly surprised?: boolean;
    /** In the air with nothing left and both speeds: "Mover" stays, to land. */
    readonly mayLand?: boolean;
    /** No map, or a surprised character: the metres stay on the walker, "Mover" goes. */
    readonly blocked: boolean;
    readonly attacksLeft: number;
    readonly attacksPerAction: number;
  },
): { readonly canMove: boolean; readonly shapes: EconomyShape[] } {
  const line = moveLine(own, o.grappled, o.surprised);
  return {
    canMove: (line.canMove || (!!o.mayLand && !o.grappled)) && !o.blocked,
    shapes: economyShapes(own, {
      attacksLeft: o.attacksLeft,
      attacksPerAction: o.attacksPerAction,
      surprised: o.surprised,
      moveText: line.canMove ? line.left : null,
    }),
  };
}

/** The movement the Mover row reads: the feet left, the pill ("Restam 6,9 m") and the sentence that says what the turn allows. */
export function movementOf(
  own: Combatant,
  held: { readonly grappled?: boolean; readonly surprised?: boolean } | undefined,
): { readonly left: number; readonly pill: string; readonly text: string } {
  const left = own.movementLeftFt;
  if (held?.surprised) {
    return { left: 0, pill: 'Sem movimento', text: SURPRISED_UNAVAILABLE };
  }
  if (held?.grappled) {
    // Grappled: the speed is 0 (SRD 5.1, Conditions), and the line says why.
    return { left: 0, pill: 'Sem movimento', text: `Indisponível: ${grappledWord(own.label)}.` };
  }
  // Tenths of a foot, metres with one decimal ("Restam 6,9 m").
  const leftM = metersFixed(own.movementLeftDft / 10);
  const sentence = `${leftM} (${squaresText(reachSquares(left))})`;
  let text = 'Você já usou todo o movimento deste turno.';
  if (left > 0 && own.disengaged) {
    text = tight(`Dá para andar até ${sentence} sem provocar.`);
  } else if (left > 0) {
    text = tight(
      own.movementUsedDft > 0
        ? `Você já andou ${metersFixed(own.movementUsedDft / 10)}. Dá para andar mais ${sentence}.`
        : `Você ainda não andou. Dá para andar até ${sentence}.`,
    );
  }
  return { left, pill: left > 0 ? tight(`Restam ${leftM}`) : 'Sem movimento', text };
}

/** Why the first standard action that is off is off, or `''`. */
export function firstWhy(actions: readonly ActionOption[]): string {
  const first = actions.find((a) => !a.enabled);
  return first ? reasonText(first.reason) : '';
}
