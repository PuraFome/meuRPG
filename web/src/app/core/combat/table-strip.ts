import type { Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import { article } from '../format/article';
import { isDown, ownCombatant, roundLabel, turnBanner } from './combat-view';
import { leftCard } from './left-words';
import type { WaitingQuestion } from './waiting-question';

/** The title of the turn card, which the strip says too: a character that left, a fallen one, else whose turn. */
export function turnTitle(e: Encounter): string {
  const own = ownCombatant(e);
  const banner = turnBanner(e);
  const gone = leftCard(e, own);
  if (gone) {
    return gone.title;
  }
  return own && isDown(own) && banner.mine
    ? `${own.label} está ${article(own.label) === 'a' ? 'caída' : 'caído'}`
    : banner.title;
}

export interface StripView {
  readonly tone: 'warning' | 'danger';
  readonly icon: string;
  readonly title: string;
  readonly line: string;
  readonly go: 'Jogar' | 'Responder' | null;
}

/** One strip at a time: the question, then the turn, then a hit, which takes the second line of the other two. */
export function tableStrip(
  e: Encounter | null,
  waits: 'question' | 'turn' | null,
  question: WaitingQuestion | null,
  hit: string | null,
  pv: { readonly current: number; readonly max: number } | null,
): StripView | null {
  if (!e) {
    return null;
  }
  const left = pv ? ` Restam ${pv.current} de ${pv.max}\u00a0PV.` : '';
  const second = hit ? `${hit}${left}` : '';
  if (waits === 'question' && question) {
    const line = second || question.line;
    return { tone: 'warning', icon: question.icon, title: question.title, line, go: 'Responder' };
  }
  if (waits === 'turn') {
    const after = turnBanner(e).after;
    const next = after ? ` · em seguida: ${after.name}` : '';
    const line = second || `${roundLabel(e.round)}${next}`;
    return { tone: 'warning', icon: 'swords', title: turnTitle(e), line, go: 'Jogar' };
  }
  if (!hit) {
    return null;
  }
  const at = hit.indexOf(': ');
  const title = at < 0 ? hit.slice(0, -1) : hit.slice(0, at);
  const line = `${at < 0 ? '' : hit.slice(at + 2)}${left}`.trim();
  return { tone: 'danger', icon: 'swords', title, line, go: null };
}
