// Why a part of the turn cannot end (#1917), said by the end button before it is pressed.
import type { Combatant, Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import { type OwedDamage, owedSentence, owedTitle } from './owed-damage';
import { isMasterWait } from './reactions';

export interface TurnHold {
  /** The bold start of the sentence. */
  readonly lead: string;
  readonly rest: string;
  /** The damage the player has to roll; `null` for a wait. */
  readonly owed: OwedDamage | null;
  /** The master's wait: its sentence takes the id the held rows point to. */
  readonly master: boolean;
  /** Whether the roll's button stands by this end button: on a creature's page its block and the notices have it. */
  readonly button: boolean;
}

/** Who ends with these members: they and the creatures that act on their bonus action. */
export function partIds(e: Encounter, members: readonly Combatant[]): ReadonlySet<string> {
  return new Set(
    members.flatMap((m) => [
      m.id,
      ...e.combatants
        .filter((c) => c.actsOnOwnerBonus && c.ownerCharacterId === m.characterId && m.characterId)
        .map((c) => c.id),
    ]),
  );
}

const more = (count: number) => (count > 1 ? `, e mais ${count - 1}` : '');

/** What holds the part of `ids`: a damage of theirs to roll, then the player's own question (`asks`, `''` with none),
 * then a damage that waits, then the combat's wait; else `null`. */
export function turnHold(
  notices: readonly OwedDamage[],
  ids: ReadonlySet<string>,
  waiting: { readonly title: string; readonly detail: string } | null,
  asks = '',
): TurnHold | null {
  const held = notices.filter((n) => ids.has(n.damage.attackerId));
  const rolls = held.filter((n) => n.kind !== 'wait');
  const hold = { owed: null, master: false, button: true };
  if (rolls.length > 0) {
    const lead = `${owedTitle(rolls[0])}:`;
    return { ...hold, lead, rest: owedSentence(rolls).slice(lead.length), owed: rolls[0] };
  }
  if (asks) {
    return { ...hold, lead: asks, rest: '' };
  }
  if (held.length > 0) {
    const [first] = held;
    const what = first.damage.healing ? 'cura' : 'dano';
    return {
      ...hold,
      lead: `Esperando o mestre aplicar ${first.amount} de ${what}:`,
      rest: ` ${first.lines[0]}${more(held.length)}.`,
    };
  }
  return (
    waiting && {
      ...hold,
      lead: `${waiting.title}.`,
      rest: waiting.detail && ` ${waiting.detail}`,
      master: isMasterWait(waiting.title),
    }
  );
}
