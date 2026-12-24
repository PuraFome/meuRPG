import { article } from '../format/article';
import { distanceText } from '../units';
import { type CombatLogEntry } from '../../../gen/meurpg/play/v1/combat_pb';
import { conditionName } from './conditions';
import { LogContext, LogLine } from './combat-log-types';

/** "no Toren", "na Brisa". */
export function inThe(name: string): string {
  return `${article(name) === 'a' ? 'na' : 'no'} ${name}`;
}

/** "o Goblin 1", "a Brisa". */
export function the(name: string): string {
  return `${article(name)} ${name}`;
}

/** The part a removal line names: "o Ataque Furtivo", "outra fonte" for a part hidden from the reader, "um extra" when none is named. */
export function removedName(name: string): string {
  if (name === '') {
    return 'um extra';
  }
  return name.toLowerCase() === 'outra fonte' ? 'outra fonte' : the(name);
}

/** "o Goblin 1", "Brisa": a creature has an article, a player's character does not. */
export function subject(label: string, ctx: LogContext): string {
  return ctx.players.has(label) ? label : the(label);
}

/** "do Hobgoblin", "de Brisa". */
export function ofSubject(label: string, ctx: LogContext): string {
  return ctx.players.has(label)
    ? `de ${label}`
    : `${article(label) === 'a' ? 'da' : 'do'} ${label}`;
}

/**
 * What the log says of a push after a failed save: "empurrão de 3 m · 2 quadrados", "empurrão de 1,5 m · 1 quadrado, que
 * parou antes: parede, porta, borda do mapa ou criatura", "não saiu do lugar: parede, porta, borda do mapa ou criatura", or, in a
 * combat with no map, that the table places the creature. Empty when nobody was pushed.
 */
export function pushText(push: {
  pushedFt: number;
  pushStopped: boolean;
  pushNoMap: boolean;
  pulled?: boolean;
}): string {
  if (push.pushNoMap) {
    return 'o mestre posiciona a criatura, porque o combate não tem mapa';
  }
  const blockers = 'parede, porta, borda do mapa ou criatura';
  if (push.pushedFt > 0) {
    return `${push.pulled ? 'puxão' : 'empurrão'} de ${distanceText(push.pushedFt)}${push.pushStopped ? `, que parou antes: ${blockers}` : ''}`;
  }
  return push.pushStopped ? `não saiu do lugar: ${blockers}` : '';
}

/** The rows under the line's sentence, with those every kind may have. */
export function lineNotes(e: CombatLogEntry, line: LogLine): LogLine['notes'] {
  // "<nome> usou a Inspiração.": the server sends it only to the master and the roller's player, so a line that has it shows it.
  const notes = e.favorTextPt ? [...(line.notes ?? []), e.favorTextPt] : line.notes;
  if (e.fell.length === 0) {
    return notes;
  }
  // Who the action of the line made fall prone, a sentence each; the server names only those the reader may read.
  const fallen = e.fell.map((who) => `${who} ficou ${conditionName('condition:prone')}.`);
  return [...(notes ?? []), fallen.join(' ')];
}

/** " equipou Escudo (ação)": a swap of gear in the combat, and what it spent. */
export function gearSwapText(gear: { equipped: boolean; namePt: string; cost: string }): string {
  const cost =
    gear.cost === 'free'
      ? ' (grátis)'
      : gear.cost === 'action'
        ? ' (ação)'
        : gear.cost === 'extra_action'
          ? ' (ação extra)'
          : '';
  return ` ${gear.equipped ? 'equipou' : 'guardou'} ${gear.namePt}${cost}`;
}
