// The words of a player's character that left a running fight (#1662): the question, the log's line and the card.
import type { Combatant, Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import { article } from '../format/article';
import { listNames } from './conditions';
import { manyOf } from './initiative-fix';

/** The creatures that leave with their character, counted by kind: "os 3 Lobos Sombrios", "o Lobo Sombrio", "o Corvo". */
export function creatureParts(names: readonly string[]): string[] {
  const kinds = new Map<string, string[]>();
  for (const name of names) {
    const base = name.replace(/\s+\d+$/, '');
    kinds.set(base, [...(kinds.get(base) ?? []), name]);
  }
  return [...kinds.values()].map((of) => {
    if (of.length === 1) {
      return `${article(of[0])} ${of[0]}`;
    }
    const many = manyOf(of[0]);
    return `${many.feminine ? 'as' : 'os'} ${of.length} ${many.name}`;
  });
}

/** What the turn card says to the player whose character left (the server sends a player only their own), or `null`. */
export function leftCard(e: Encounter, own: Combatant | null) {
  const gone = own ? undefined : e.leftCharacters.at(-1);
  if (!gone) {
    return null;
  }
  const { label, creatures } = gone;
  const verb = creatures.length > 0 ? 'saíram' : 'saiu';
  return {
    label,
    title: `${listNames([label, ...creatureParts(creatures)])} ${verb} do combate`,
    text: `Os PV e os efeitos ficam com ${label}. Se ${label} voltar ao combate, você rola a iniciativa aqui.`,
  };
}
