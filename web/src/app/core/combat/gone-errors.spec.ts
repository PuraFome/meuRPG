import { Code, ConnectError } from '@connectrpc/connect';

import { combatErrorMessage } from './combat-errors';
import { goneError } from './gone-errors';

const of = (code: Code) => new ConnectError('x', code);

describe('goneError', () => {
  it('names what is gone by the code its own call gets, and says the screen was updated only when it was', () => {
    expect(goneError('damage', of(Code.NotFound))).toBe('Esse dano não existe mais.');
    expect(goneError('offer', of(Code.Aborted))).toBe('Essa oferta não existe mais.');
    expect(goneError('offer', of(Code.Aborted), undefined, true)).toBe(
      'Essa oferta não existe mais. A tela foi atualizada.',
    );
    expect(goneError('request', of(Code.NotFound))).toBe('Essa pergunta não existe mais.');
    expect(goneError('question', of(Code.NotFound))).toBe('Essa pergunta não existe mais.');
  });

  it('says one sentence for every question a player may not answer: gone, or left to the master', () => {
    const denied = 'Você não pode mais responder a essa pergunta.';
    expect(goneError('question', of(Code.PermissionDenied))).toBe(denied);
    expect(goneError('aimed', of(Code.PermissionDenied))).toBe(denied);
  });

  it('says a roll of damage can no longer be made, gone or with its target out of sight', () => {
    expect(goneError('roll', of(Code.NotFound))).toBe('Você não pode mais rolar esse dano.');
  });

  it.each([
    ['damage', Code.Unavailable],
    ['damage', Code.PermissionDenied],
    ['offer', Code.NotFound], // the reactor is out of sight: the offer may be there
    ['request', Code.PermissionDenied], // taking a request back is no answer
    ['aimed', Code.NotFound], // the target is out of sight: the question may be there
    ['question', Code.Aborted],
  ] as const)('leaves a %s refused with code %i to the words of the combat', (about, code) => {
    expect(goneError(about, of(code), 'responder', true)).toBe(
      combatErrorMessage(of(code), 'responder'),
    );
  });
});
