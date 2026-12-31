import { Code, ConnectError } from '@connectrpc/connect';

import { combatErrorMessage } from './combat-errors';

/** What a call was about, when it is something inside the fight: its `not_found` is that thing gone, not the combat. */
const GONE = {
  damage: 'Esse dano não existe mais.',
  offer: 'Essa oferta não existe mais.',
  question: 'Essa pergunta não existe mais.',
} as const;

/** The words of a refused call about a damage, an offer or a question; `reread` when the caller reads the combat again. */
export function goneError(
  about: keyof typeof GONE,
  err: unknown,
  what?: string,
  reread = false,
): string {
  if (ConnectError.from(err, Code.Unavailable).code !== Code.NotFound) {
    return combatErrorMessage(err, what);
  }
  return reread ? `${GONE[about]} A tela foi atualizada.` : GONE[about];
}
