import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { getEncounterRPC } from './combat-support';
import { aimBowAtPensantus, hiddenAttackFight, KEEP, REASON, REMINDER, REVEAL, openRollMode, rollMode, SNEAK, typeHit } from './hidden-attack-support';
import { closeFight } from './initiative-fix-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { newSignedInContext, openCombatLog } from './support';

// The attack of a creature the master hid (#1916, MR-013, RN-34, RN-10): advantage proposed with its reason, a reminder to
// show the creature, and nothing of either on the attacked player's screen.

test(
  'o Goblin 3 escondido atira em Pensantus: vantagem com o motivo, o lembrete só para o mestre, e "Revelar" mostra o goblin ao jogador',
  { tag: ['@MR-013', '@RN-34', '@RN-10'] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
    const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
    const m = await master.newPage();
    const p = await player.newPage();
    let campaignId = '';
    try {
      await m.goto('/');
      await p.goto('/');
      const fight = await hiddenAttackFight(m, p, `Ataque escondido ${Date.now()}`);
      campaignId = fight.table.campaignId;
      await openSessionPage(m, campaignId);
      await openSessionPage(p, campaignId);

      const card = await aimBowAtPensantus(m);
      await openRollMode(card);
      const advantage = rollMode(card, 'Vantagem');
      const normal = rollMode(card, 'Normal');
      await expect(advantage.radio).toBeChecked();
      await expect(card.getByText(REASON, { exact: true })).toBeVisible();
      await normal.label.click();
      await expect(normal.radio).toBeChecked();
      await expect(card.getByLabel('Motivo')).toHaveCount(0);
      await advantage.label.click();
      await expect(advantage.radio).toBeChecked();
      await typeHit(card);

      const reminder = card.locator('app-hidden-reminder');
      await expect(reminder.getByRole('status').getByRole('paragraph')).toHaveText(`${REMINDER} O ${SNEAK} continua escondido dos jogadores.`);
      const reveal = reminder.getByRole('button', { name: REVEAL });
      await expect(reveal).toBeVisible();
      await expect(reminder.getByRole('button', { name: KEEP })).toBeVisible();

      // The attacked player, on the page that has the attack's revision.
      await waitForEncounterRevision(p, await getEncounterRPC(m, campaignId));
      await expect(p.getByRole('heading', { name: 'Vez do mestre' })).toBeVisible();
      await expect(p.locator('body')).not.toContainText(SNEAK);
      await expect(p.locator('body')).not.toContainText('que você escondeu');
      await expect(p.locator('body')).not.toContainText(REMINDER);
      const log = await openCombatLog(p);
      await expect(log).not.toContainText(SNEAK);
      await p.keyboard.press('Escape');

      await reveal.click();
      await expect(reminder.getByRole('button', { name: REVEAL })).toBeHidden();
      await expect(p.getByRole('list', { name: 'Ordem de iniciativa' })).toContainText(SNEAK);
    } finally {
      await closeFight(m, campaignId, [master, player]);
    }
  },
);
