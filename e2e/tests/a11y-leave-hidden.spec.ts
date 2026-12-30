import { expect, type Browser } from '@playwright/test';
import { test } from './diagnostics';

import { expectScreenPasses, sizeOf } from './a11y-support';
import { aimBowAtPensantus, hiddenAttackFight, REMINDER, typeHit } from './hidden-attack-support';
import { closeFight } from './initiative-fix-support';
import { applyDamage, askToRemove, CARD_TITLE, goblinHits, leaveFight, rollDamage, WAITS_ROLL } from './leave-fight-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { authStatePath } from './support';

/** The reminder under a hidden creature's attack (#1916), and the question of "Remover do combate", off and on, with the
 * card of the player whose character left (#1662). */
async function scanScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = sizeOf(width);
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const sneak = await hiddenAttackFight(m, p, `Acessibilidade escondido ${Date.now()}`);
    campaignId = sneak.table.campaignId;
    await openSessionPage(m, campaignId);
    const card = await aimBowAtPensantus(m);
    await typeHit(card);
    await expect(card.locator('app-hidden-reminder').getByRole('status')).toContainText(REMINDER);
    await expectScreenPasses(m, `Lembrete do ataque de quem está escondido ${where}`);
    await closeFight(m, campaignId, []);
    campaignId = '';

    await m.goto('/');
    await p.goto('/');
    const fight = await leaveFight(m, p, `Acessibilidade saída ${Date.now()}`);
    campaignId = fight.table.campaignId;
    const damage = await goblinHits(m, fight);
    await openSessionPage(m, campaignId);
    await openSessionPage(p, campaignId);
    const { question, remove } = await askToRemove(m);
    await expect(question.getByRole('status')).toHaveText(WAITS_ROLL);
    await expect(remove).toBeDisabled();
    await expectScreenPasses(m, `Remover do combate, com o dano que espera ${where}`);

    await rollDamage(m, fight, damage);
    const applied = await applyDamage(m, fight, damage);
    await waitForEncounterRevision([m, p], applied);
    await expect(remove).toBeEnabled();
    await expectScreenPasses(m, `Remover do combate, pronto ${where}`);

    await remove.click();
    await expect(p.getByRole('heading', { name: CARD_TITLE })).toBeVisible();
    await expectScreenPasses(p, `Cartão de quem saiu do combate, jogador ${where}`);
  } finally {
    await closeFight(m, campaignId, [master, player]);
  }
}

for (const [scheme, width] of [['light', 1280], ['light', 390], ['dark', 1280], ['dark', 390]] as const) {
  test(
    `o lembrete do atacante escondido e a saída de um combate passam no axe e nas conferências de layout no tema ${scheme === 'light' ? 'claro' : 'escuro'}, em ${width}px`,
    { tag: ['@a11y', '@MR-013'] },
    async ({ browser }) => {
      test.setTimeout(300_000);
      await scanScreens(browser, scheme, width);
    },
  );
}
