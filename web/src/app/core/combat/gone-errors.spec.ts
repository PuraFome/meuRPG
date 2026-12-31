import { Code, ConnectError } from '@connectrpc/connect';

import { combatErrorMessage } from './combat-errors';
import { goneError } from './gone-errors';

const notFound = new ConnectError('x', Code.NotFound);

describe('goneError', () => {
  it('names what is gone, and says the screen was updated only when it was', () => {
    expect(goneError('damage', notFound)).toBe('Esse dano não existe mais.');
    expect(goneError('offer', notFound, undefined, true)).toBe(
      'Essa oferta não existe mais. A tela foi atualizada.',
    );
    expect(goneError('question', notFound)).toBe('Essa pergunta não existe mais.');
  });

  it('leaves every other refusal to the words of the combat', () => {
    const lost = new ConnectError('x', Code.Unavailable);
    expect(goneError('damage', lost, 'rolar o dano', true)).toBe(
      combatErrorMessage(lost, 'rolar o dano'),
    );
  });
});
