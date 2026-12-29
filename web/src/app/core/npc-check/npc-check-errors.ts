import { Code, ConnectError } from '@connectrpc/connect';

import { ResourceBlockedReason } from '../../../gen/meurpg/play/v1/resources_pb';
import { sessionClosed } from '../combat/combat-errors';
import { isRateLimited } from '../connect/connect-errors';
import { answerLost } from '../connect/idempotency';
import { resourceBlocked } from '../resources/resources-errors';
import { ofName } from './npc-check-picker';

/** A refusal of the master's roll, in the sheet's notice: a bold lead and the sentence after it. */
export interface RollError {
  readonly lead: string;
  readonly text: string;
  /** A combat is open: the entry "Teste de um NPC" stays in place and says so. */
  readonly combat: boolean;
}

/** A refusal of the bard's answer. */
export interface CutError {
  readonly lead: string;
  readonly text: string;
  /** The question is over (answered or gone): the sheet has nothing left to try and only closes. */
  readonly closed: boolean;
}

/** The app keeps the key of an unanswered request, so pressing again gets the roll that was made, if one was. */
const SAME_ROLL = 'Aperte de novo: o app pede a mesma rolagem.';
const SAME_REQUEST = 'Aperte de novo: o app repete o mesmo pedido.';

/** Whether the call may have been carried out. One refused for asking too often looks lost and was not: nothing was done. */
export function outcomeLost(err: unknown): boolean {
  return answerLost(err) && !isRateLimited(err);
}

/**
 * What `RollNpcCheck` failed with: a combat in the way, no open session, a lost answer (the check may have been rolled), or
 * another refusal, which rolled nothing.
 */
export function rollErrorOf(err: unknown, creature: string): RollError {
  if (resourceBlocked(err)?.reason === ResourceBlockedReason.COMBAT_OPEN) {
    return {
      lead: 'Um combate começou.',
      text: `O teste ${ofName(creature)} não foi rolado: os testes agora são do combate.`,
      combat: true,
    };
  }
  if (sessionClosed(err)) {
    return { lead: 'Só numa sessão aberta.', text: 'Nada foi rolado.', combat: false };
  }
  if (outcomeLost(err)) {
    return { lead: 'Não deu para saber se o teste foi rolado.', text: SAME_ROLL, combat: false };
  }
  return {
    lead: 'Não deu para rolar agora.',
    text: 'Nada foi rolado. Tente de novo.',
    combat: false,
  };
}

/** "Continuar sem esperar" that did not get through. */
export function skipErrorText(err: unknown): string {
  return outcomeLost(err)
    ? `Não deu para saber se a espera acabou. ${SAME_REQUEST}`
    : 'Não deu para continuar sem esperar agora. Tente de novo.';
}

/** Said beside the entry while a combat is open. */
export const COMBAT_OPEN_TEXT = 'Há um combate aberto: os testes das criaturas são do combate.';
/** The picker that could not be read. */
export const PICKER_ERROR_TEXT = 'Não deu para ler as criaturas.';

/** The server took neither a cut nor a pass, or its answer never came. */
function cutFailure(err: unknown, cut: boolean, unsure: boolean): CutError {
  if (outcomeLost(err)) {
    return cut
      ? { lead: 'Não deu para saber se o corte foi feito.', text: SAME_ROLL, closed: false }
      : { lead: 'Não deu para saber se você deixou passar.', text: SAME_REQUEST, closed: false };
  }
  if (!cut) {
    return { lead: 'Não deu para deixar passar agora.', text: 'Tente de novo.', closed: false };
  }
  const text = unsure ? 'Tente de novo.' : 'Nada foi gasto. Tente de novo.';
  return { lead: 'Não deu para cortar agora.', text, closed: false };
}

/**
 * What the bard's answer that did not get through says. `unsure` is that an earlier cut of this question got no answer: then
 * nothing says that nothing was spent.
 */
export function cutErrorOf(err: unknown, cut: boolean, unsure = false): CutError {
  const connectErr = ConnectError.from(err, Code.Unavailable);
  const blocked = resourceBlocked(err);
  const nothingSpent = unsure ? '' : 'Nada foi gasto.';
  if (blocked && cut) {
    return {
      lead: 'Não dá para cortar agora.',
      text: `${unsure ? '' : 'Nada foi gasto. '}Você ainda pode deixar passar.`,
      closed: false,
    };
  }
  // not_found, or no open session: the question is gone (closed, passed on by the server, or the bard's player left the scene).
  if (connectErr.code === Code.NotFound || sessionClosed(err)) {
    return { lead: 'A pergunta já foi encerrada.', text: nothingSpent, closed: true };
  }
  // failed_precondition: this bard answered it already.
  if (connectErr.code === Code.FailedPrecondition && !blocked) {
    return { lead: 'Essa pergunta já foi respondida.', text: nothingSpent, closed: true };
  }
  return cutFailure(err, cut, unsure);
}
