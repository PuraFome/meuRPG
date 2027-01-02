import { expect, type Browser, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { expectScreenPasses, sizeOf } from './a11y-support';
import { combatRPC, type Encounter } from './combat-support';
import { aimBowAtPensantus, hiddenAttackFight, REASON, REMINDER, openRollMode, rollMode, typeHit, typeMiss } from './hidden-attack-support';
import { closeFight } from './initiative-fix-support';
import { applyDamage, askToRemove, CARD_TITLE, goblinHits, leaveFight, rollDamage, WAITS_ROLL } from './leave-fight-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { authStatePath, callRPC } from './support';

/** The master takes back the last thing done in the combat, as the log's "Desfazer última ação" does. */
async function undoLast(master: Page, campaignId: string, encounterId: string): Promise<Encounter> {
  const res = await callRPC(master, 'meurpg.play.v1.CombatService/ListCombatLog', { campaignId, encounterId });
  expect(res.ok(), await res.text()).toBeTruthy();
  return combatRPC(master, 'UndoLastAction', { campaignId, encounterId, expectedEventId: (await res.json()).undoableEventId });
}

/** A hidden creature's attack (#1916): the reason before the roll, "Normal" chosen, the miss and the reminder under the hit.
 * And the question of "Remover do combate", off and on, with the card of the player whose character left (#1662). */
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
    await openRollMode(card);
    const advantage = rollMode(card, 'Vantagem');
    const normal = rollMode(card, 'Normal');
    await expect(advantage.radio).toBeChecked();
    await expect(card.getByText(REASON, { exact: true })).toBeVisible();
    await expectScreenPasses(m, `O motivo da vantagem antes de rolar ${where}`);
    await normal.label.click();
    await expect(normal.radio).toBeChecked();
    await expectScreenPasses(m, `Normal escolhido no ataque de quem está escondido ${where}`);
    await advantage.label.click();
    await expect(advantage.radio).toBeChecked();
    await typeMiss(card);
    await expect(card.locator('app-hidden-reminder').getByRole('status')).toContainText(REMINDER);
    await expectScreenPasses(m, `O erro do ataque de quem está escondido ${where}`);

    // The miss undone, the same attack again, now a hit.
    await waitForEncounterRevision(m, await undoLast(m, campaignId, sneak.encounter.id));
    await openSessionPage(m, campaignId);
    await typeHit(await aimBowAtPensantus(m));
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
      test.setTimeout(360_000);
      await scanScreens(browser, scheme, width);
    },
  );
}
