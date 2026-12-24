/**
 * The damage figures of a stat block's attack (#1034): the grip, the size or the form the master chooses, and the ones
 * the app picks. The server says which there are and which is in force; this is only how they are written.
 */
import type { PendingDamage } from '../../../gen/meurpg/play/v1/combat_pb';
import { type Attack, DamageFigureKind } from '../../../gen/meurpg/rules/v1/rules_pb';

/** The words of a figure, and of the one listed first beside it (empty where no screen says it). */
const WORDS: Partial<Record<DamageFigureKind, readonly [first: string, other: string]>> = {
  [DamageFigureKind.TWO_HANDS]: ['uma mão', 'duas mãos'],
  [DamageFigureKind.ENLARGED]: ['tamanho normal', 'aumentado'],
  [DamageFigureKind.SMALL_OR_MEDIUM_FORM]: ['forma normal', 'forma Pequena ou Média'],
  [DamageFigureKind.HALF_HIT_POINTS]: ['', 'metade dos PV'],
  [DamageFigureKind.THROWN]: ['', 'arremessada'],
};

/** "1d10 + 2", on one line. */
export function figureDice(dice: string): string {
  return dice.replace(
    /\s*([+-])\s*/g,
    (_, sign: string) => `\u00a0${sign === '-' ? '−' : '+'}\u00a0`,
  );
}

/** The figures the master may choose; a list not filled reads as none. */
export function choosable(a: Attack): Attack['figures'] {
  return a.figures ?? [];
}

export function inForce(a: Attack): DamageFigureKind {
  return a.figureInForce?.kind ?? DamageFigureKind.UNSPECIFIED;
}

/** The attack with the dice it will roll: those of the figure `kind` it has to choose, else of the one in force. */
export function withFigure(a: Attack, kind: DamageFigureKind): Attack {
  const f = choosable(a).find((x) => x.kind === kind) ?? a.figureInForce;
  return f?.damage ? { ...a, damage: f.damage } : a;
}

/** "Uma mão · 1d8 + 2" and "Duas mãos · 1d10 + 2": the choices of the strip; none for an attack that asks nothing. */
export function figureChoices(a: Attack): { value: DamageFigureKind; label: string }[] {
  const words = WORDS[choosable(a)[1]?.kind ?? DamageFigureKind.UNSPECIFIED];
  return words
    ? choosable(a).map((f, i) => {
        const word = words[i === 0 ? 0 : 1];
        const label = `${word.charAt(0).toUpperCase()}${word.slice(1)} · ${figureDice(f.damage)}`;
        return { value: f.kind, label };
      })
    : [];
}

/** The app's pick while it counts: a swarm at half of its hit points or fewer. `''` otherwise. */
export function appPickLine(a: Attack): string {
  const pick = a.appFigure;
  return pick?.kind === DamageFigureKind.HALF_HIT_POINTS
    ? `Com metade dos PV ou menos: ${figureDice(pick.damage)} no lugar de ${figureDice(a.damage)}.`
    : '';
}

/** The word of the figure the damage rolls: the pending damage's own, or the first one's beside a choice of the attack. */
function figureWord(kind: DamageFigureKind, a: Attack | undefined): string {
  if (kind !== DamageFigureKind.UNSPECIFIED) {
    return WORDS[kind]?.[1] ?? '';
  }
  return WORDS[(a && choosable(a)[1]?.kind) || DamageFigureKind.UNSPECIFIED]?.[0] ?? '';
}

/** The figure's own dice: the attack's, else the damage's, which a critical hit has doubled. */
function diceOfFigure(p: PendingDamage, a: Attack | undefined): string {
  const listed = [...(a ? choosable(a) : []), ...(a?.appFigure ? [a.appFigure] : [])];
  const known = listed.find((f) => f.kind === p.figure)?.damage;
  if (known) {
    return figureDice(known);
  }
  const bonus = p.bonus ? `${p.bonus > 0 ? '+' : ''}${p.bonus}` : '';
  return p.critical || !p.diceCount ? '' : figureDice(`${p.diceCount}d${p.diceSides}${bonus}`);
}

/** "Espada longa · 1d10 + 2, duas mãos": the damage card's line, only for an attack with more than one figure. */
export function figureLine(p: PendingDamage, a: Attack | undefined, weapon: string): string {
  const word = figureWord(p.figure, a);
  if (!word) {
    return '';
  }
  const dice = diceOfFigure(p, a);
  const what = dice ? `${dice}, ${word}` : word;
  const name = a ? a.namePt || a.name : weapon;
  return name ? `${name} · ${what}` : what;
}

/** A damage with no die to roll, neither its own nor a part's: nobody is asked for one. */
export function isFlatDamage(p: PendingDamage): boolean {
  return !p.diceCount && !p.extraDiceCount && !(p.parts ?? []).some((x) => x.diceCount > 0);
}
