// Why a part of the turn cannot end (#1917), said by the end button before it is pressed.
import type { Combatant, Encounter, PendingDamage } from '../../../gen/meurpg/play/v1/combat_pb';
import { type OwedDamage, owedSentence, owedTitle, owedVerb } from './owed-damage';
import { isMasterWait } from './reactions';

/** `roll` and `sum`: the player's own dice; `wait`: the master applies; `master` and `other`: the combat's wait. */
export type HoldKind = 'roll' | 'sum' | 'wait' | 'master' | 'other';

export interface TurnHold {
  readonly kind: HoldKind;
  /** The bold start of the sentence. */
  readonly lead: string;
  readonly rest: string;
  /** What the button beside the end button rolls, with its words; `null` for a wait. */
  readonly damage: PendingDamage | null;
  readonly verb: string;
}

/** Who ends with these members, as the server counts them (`turnPartOf`): they and the creatures that act on their bonus action. */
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

/** What holds the part of `ids`: a damage of theirs first (a roll before a wait), then the combat's wait; else `null`. */
export function turnHold(
  notices: readonly OwedDamage[],
  ids: ReadonlySet<string>,
  waiting: { readonly title: string; readonly detail: string } | null,
): TurnHold | null {
  const held = notices.filter((n) => ids.has(n.damage.attackerId));
  const rolls = held.filter((n) => n.kind !== 'wait');
  if (rolls.length > 0) {
    const [first] = rolls;
    const lead = `${owedTitle(first)}:`;
    return {
      kind: first.kind,
      lead,
      rest: owedSentence(rolls).slice(lead.length),
      damage: first.damage,
      verb: owedVerb(first),
    };
  }
  if (held.length > 0) {
    const [first] = held;
    const what = first.damage.healing ? 'cura' : 'dano';
    return {
      kind: 'wait',
      lead: `Esperando o mestre aplicar ${first.amount} de ${what}:`,
      rest: ` ${first.lines[0]}${more(held.length)}.`,
      damage: null,
      verb: '',
    };
  }
  if (!waiting) {
    return null;
  }
  const master = isMasterWait(waiting.title);
  return {
    kind: master ? 'master' : 'other',
    lead: master ? `${waiting.title}.` : `${waiting.title}:`,
    rest: master ? waiting.detail && ` ${waiting.detail}` : ' a vez continua quando responderem.',
    damage: null,
    verb: '',
  };
}
