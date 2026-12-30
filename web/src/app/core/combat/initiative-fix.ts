// The words of a corrected initiative (#1668), shared by the order's row, the player's notice, the log and the undo.
import { type Combatant, CombatantKind, FirstTurn } from '../../../gen/meurpg/play/v1/combat_pb';
import { article } from '../format/article';

/** "de Toren" for a player's character, which takes no article; "do Goblin 1" for a creature. */
export function ofCombatant(label: string, player: boolean): string {
  return `${player ? 'de' : article(label) === 'a' ? 'da' : 'do'} ${label}`;
}

export function ofOne(c: Combatant): string {
  return ofCombatant(c.label, c.kind === CombatantKind.PLAYER);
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
