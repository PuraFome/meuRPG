import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  GameSessionBlockedReason,
  GameSessionBlockedSchema,
} from '../../../gen/meurpg/play/v1/play_pb';
import {
  ResourceBlockedReason,
  ResourceBlockedSchema,
} from '../../../gen/meurpg/play/v1/resources_pb';
import { cutErrorOf, rollErrorOf, skipErrorText } from './npc-check-errors';

const failed = (code: Code, detail?: ConstructorParameters<typeof ConnectError>[3]) =>
  new ConnectError('x', code, undefined, detail);
/** The limit's refusal as the transport hands it on: `unavailable`, with the wait in `Retry-After`. */
const limited = () => new ConnectError('x', Code.Unavailable, new Headers({ 'Retry-After': '3' }));
const blocked = (reason: ResourceBlockedReason) =>
  failed(Code.FailedPrecondition, [
    { desc: ResourceBlockedSchema, value: create(ResourceBlockedSchema, { reason }) },
  ]);

describe('rollErrorOf', () => {
  it('says a combat began and the check was not rolled, and marks the combat', () => {
    expect(rollErrorOf(blocked(ResourceBlockedReason.COMBAT_OPEN), 'Capitão bandido')).toEqual({
      lead: 'Um combate começou.',
      text: 'O teste de Capitão bandido não foi rolado: os testes agora são do combate.',
      combat: true,
    });
  });

  it('says only an open session takes the roll', () => {
    const err = failed(Code.FailedPrecondition, [
      {
        desc: GameSessionBlockedSchema,
        value: create(GameSessionBlockedSchema, {
          reason: GameSessionBlockedReason.NO_OPEN_SESSION,
        }),
      },
    ]);
    expect(rollErrorOf(err, 'Espião')).toEqual({
      lead: 'Só numa sessão aberta.',
      text: 'Nada foi rolado.',
      combat: false,
    });
  });

  it('says nothing was rolled when the server answered with another failure', () => {
    expect(rollErrorOf(failed(Code.Internal), 'Espião')).toEqual({
      lead: 'Não deu para rolar agora.',
      text: 'Nada foi rolado. Tente de novo.',
      combat: false,
    });
  });

  it('says it does not know whether it was rolled when the answer was lost', () => {
    for (const code of [Code.Unavailable, Code.DeadlineExceeded, Code.Unknown, Code.Canceled]) {
      expect(rollErrorOf(failed(code), 'Espião')).toEqual({
        lead: 'Não deu para saber se o teste foi rolado.',
        text: 'Aperte de novo: o app pede a mesma rolagem.',
        combat: false,
      });
    }
  });
});

describe('skipErrorText', () => {
  it('says the master can try again after an answer of the server', () => {
    expect(skipErrorText(failed(Code.Internal))).toBe(
      'Não deu para continuar sem esperar agora. Tente de novo.',
    );
  });

  it('says it does not know whether the wait ended when the answer was lost', () => {
    expect(skipErrorText(failed(Code.Unavailable))).toBe(
      'Não deu para saber se a espera acabou. Aperte de novo: o app repete o mesmo pedido.',
    );
  });
});

describe('a call refused for asking too often', () => {
  it('says nothing was done, since the server did nothing', () => {
    expect(rollErrorOf(limited(), 'Espião').text).toBe('Nada foi rolado. Tente de novo.');
    expect(skipErrorText(limited())).toBe(
      'Não deu para continuar sem esperar agora. Tente de novo.',
    );
    expect(cutErrorOf(limited(), true).text).toBe('Nada foi gasto. Tente de novo.');
    expect(cutErrorOf(limited(), false).lead).toBe('Não deu para deixar passar agora.');
  });
});

describe('cutErrorOf', () => {
  it('does not say nothing was spent when the retry of a lost cut is refused another way', () => {
    expect(cutErrorOf(failed(Code.Aborted), true, true).text).toBe('Tente de novo.');
    expect(cutErrorOf(limited(), true, true).text).toBe('Tente de novo.');
    expect(cutErrorOf(blocked(ResourceBlockedReason.NO_USES_LEFT), true, true).text).toBe(
      'Você ainda pode deixar passar.',
    );
  });

  it('reads a roll answered already as a race lost and spends nothing', () => {
    expect(cutErrorOf(failed(Code.FailedPrecondition), true)).toEqual({
      lead: 'Essa pergunta já foi respondida.',
      text: 'Nada foi gasto.',
      closed: true,
    });
  });

  it('says the bard cannot cut now when the server refuses the cut for the bard', () => {
    expect(cutErrorOf(blocked(ResourceBlockedReason.NOT_AVAILABLE), true)).toMatchObject({
      lead: 'Não dá para cortar agora.',
      text: 'Nada foi gasto. Você ainda pode deixar passar.',
      closed: false,
    });
    expect(cutErrorOf(blocked(ResourceBlockedReason.NO_USES_LEFT), true).lead).toBe(
      'Não dá para cortar agora.',
    );
  });

  it('keeps the sheet open to try again when the server answered with another failure', () => {
    expect(cutErrorOf(failed(Code.Internal), true)).toEqual({
      lead: 'Não deu para cortar agora.',
      text: 'Nada foi gasto. Tente de novo.',
      closed: false,
    });
    expect(cutErrorOf(failed(Code.Internal), false)).toEqual({
      lead: 'Não deu para deixar passar agora.',
      text: 'Tente de novo.',
      closed: false,
    });
  });

  it('claims nothing about a cut or a pass whose answer was lost', () => {
    expect(cutErrorOf(failed(Code.Unavailable), true)).toEqual({
      lead: 'Não deu para saber se o corte foi feito.',
      text: 'Aperte de novo: o app pede a mesma rolagem.',
      closed: false,
    });
    expect(cutErrorOf(failed(Code.Unavailable), false)).toEqual({
      lead: 'Não deu para saber se você deixou passar.',
      text: 'Aperte de novo: o app repete o mesmo pedido.',
      closed: false,
    });
  });

  it('does not say nothing was spent once a cut may have gone through', () => {
    for (const code of [Code.NotFound, Code.FailedPrecondition]) {
      expect(cutErrorOf(failed(code), false, true).text).toBe('');
    }
  });

  it('reads a closed session as the question being closed', () => {
    const err = new ConnectError('x', Code.FailedPrecondition, undefined, [
      {
        desc: GameSessionBlockedSchema,
        value: create(GameSessionBlockedSchema, {
          reason: GameSessionBlockedReason.NO_OPEN_SESSION,
        }),
      },
    ]);
    expect(cutErrorOf(err, true).lead).toBe('A pergunta já foi encerrada.');
  });

  it('reads a question that is gone, closed or passed by the server as closed, for a cut and for a pass', () => {
    for (const cut of [true, false]) {
      expect(cutErrorOf(failed(Code.NotFound), cut)).toEqual({
        lead: 'A pergunta já foi encerrada.',
        text: 'Nada foi gasto.',
        closed: true,
      });
    }
  });
});
