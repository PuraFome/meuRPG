import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { messageBoxOf, openConversaTable } from './conversa-support';

// A sign-in that ends in the middle of the game (#1848): the page stays, says whose session ended, and brings the person back.

test('quem sai da conta no meio do jogo lê isso, não perde o que digitou e volta à mesma página ao entrar', { tag: ['@MR-051'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await openConversaTable(browser, 'Conta que saiu');
  try {
    const p = t.pensantus;
    const at = p.url();
    await messageBoxOf(p).fill('Eu abro a porta devagar.');
    await p.context().clearCookies();
    await p.getByRole('button', { name: 'Enviar', exact: true }).click();

    await expect(p.getByText('Você saiu da conta. Entre de novo para continuar.').first()).toBeVisible();
    await expect(p.getByText('Sua sessão acabou')).toHaveCount(0);
    await expect(messageBoxOf(p)).toHaveValue('Eu abro a porta devagar.');
    expect(p.url()).toBe(at);

    await p.getByRole('main').getByRole('button', { name: 'Entrar', exact: true }).first().click();
    await p.getByRole('button', { name: 'Jogador Teste', exact: true }).click();
    await expect(p).toHaveURL(at);
    await expect(messageBoxOf(p)).toBeVisible();
  } finally {
    await t.close();
  }
});
