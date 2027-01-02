import { expect, type Browser } from '@playwright/test';

import { expectScreenPasses, sizeOf } from './a11y-support';
import { attackFirstTable } from './attack-first-support';
import { test } from './diagnostics';

// The master's card as it attacks (#1906): "Como rolar o d20" folded and open, the result that takes the form's place while
// the damage waits, and the line over the form that came back; through axe and the layout checks.

async function scanCard(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const t = await attackFirstTable(browser, 'Acessibilidade ataque primeiro', sizeOf(width), colorScheme);
  const { m, card } = t;
  const where = `(${colorScheme}, ${width}px)`;
  try {
    const how = card.getByRole('button', { name: /^Como rolar o d20/ });
    await expect(how).toContainText('Normal, sugerido');
    await expectScreenPasses(m, `Cartão do NPC com o d20 dobrado ${where}`);
    await how.click();
    await expect(card.getByRole('radiogroup', { name: 'Como rolar o d20' })).toBeVisible();
    await expectScreenPasses(m, `Cartão do NPC com o d20 aberto ${where}`);
    await card.getByRole('button', { name: 'Digitar o resultado' }).click();
    await card.getByLabel(/Role 1d20/).fill('20');
    await card.getByRole('button', { name: 'Confirmar 20' }).click();
    await expect(card.getByRole('button', { name: 'Rolar dano' })).toBeVisible();
    await expectScreenPasses(m, `Dano esperando no lugar do ataque ${where}`);
    await card.getByRole('button', { name: 'Rolar dano' }).click();
    await card.getByRole('button', { name: /^Aplicar \d+ de dano$/ }).click();
    await expect(card.locator('app-npc-result .last')).toContainText(/Dano de \d+ aplicado\./);
    await expect(card.getByRole('button', { name: 'Rolar ataque' })).toBeVisible();
    await expectScreenPasses(m, `A linha do último ataque sobre o ataque ${where}`);
  } finally {
    await t.done();
  }
}

for (const [scheme, width] of [['light', 1280], ['light', 390], ['dark', 1280], ['dark', 390]] as const) {
  const theme = `no tema ${scheme === 'light' ? 'claro' : 'escuro'}, em ${width}px`;
  test(`o cartão do mestre que ataca sem rolar a tela passa no axe e no layout ${theme}`, { tag: ['@a11y', '@MR-012', '@MR-014'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await scanCard(browser, scheme, width);
  });
}
