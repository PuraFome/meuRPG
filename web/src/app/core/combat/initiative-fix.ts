// The words of a corrected initiative (#1668), shared by the order's row, the player's notice, the log and the undo.
import { type Combatant, CombatantKind, FirstTurn } from '../../../gen/meurpg/play/v1/combat_pb';
import { article } from '../format/article';
import { pluralName } from './creature-names';

/** "de Toren" for a player's character, which takes no article; "do Goblin 1" for a creature. */
export function ofCombatant(label: string, player: boolean): string {
  return `${player ? 'de' : article(label) === 'a' ? 'da' : 'do'} ${label}`;
}

export function ofOne(c: Combatant): string {
  return ofCombatant(c.label, c.kind === CombatantKind.PLAYER);
}

/** The plural of a numbered creature's label and its gender: "Lobo Sombrio 2" is "Lobos Sombrios", of "os". */
export function manyOf(label: string): { readonly name: string; readonly feminine: boolean } {
  const base = label.replace(/\s+\d+$/, '');
  return { name: pluralName(base), feminine: article(base) === 'a' };
}

/** "Os 3 Lobos Sombrios": the creatures of one casting, counted. */
export function theMany(label: string, count: number): string {
  const many = manyOf(label);
  return `${many.feminine ? 'As' : 'Os'} ${count} ${many.name}`;
}

/** "dos Lobos Sombrios", "das 2 Cobras". */
export function ofMany(label: string, count?: number): string {
  const many = manyOf(label);
  return `${many.feminine ? 'das' : 'dos'} ${count ? `${count} ` : ''}${many.name}`;
}

/** "iniciativa 19 a partir da rodada 3", for the row's description; `''` when nothing waits. */
export function laterSaid(c: Combatant): string {
  return c.initiativeNext === undefined
    ? ''
    : `iniciativa ${c.initiativeNext} a partir da rodada ${c.initiativeNextRound}`;
}

export interface CorrectionNotice {
  readonly icon: string;
  readonly lead: string;
  readonly rest: string;
}

/** What the player reads about their own corrected initiative, or `null` when no correction stands. */
export function correctionNotice(own: Combatant | null): CorrectionNotice | null {
  if (!own?.initiativeCorrected || own.initiative === undefined) {
    return null;
  }
  const next = own.initiativeNext;
  const lead = `O mestre corrigiu sua iniciativa para ${next ?? own.initiative}.`;
  if (next !== undefined) {
    return {
      icon: 'schedule',
      lead,
      rest: `Vale a partir da rodada ${own.initiativeNextRound}; até lá, continua ${own.initiative}.`,
    };
  }
  const rest = {
    [FirstTurn.UNSPECIFIED]: 'Você já agiu nesta rodada.',
    [FirstTurn.THIS_ROUND]: 'Você age nesta rodada.',
    [FirstTurn.NEXT_ROUND]: 'Você age na próxima rodada.',
  }[own.firstTurn];
  return { icon: 'check_circle', lead, rest };
}
