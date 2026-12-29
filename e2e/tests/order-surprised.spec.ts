import { expect, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { combatRPC, startEncounterRPC, tableForCombat } from './combat-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { createCharacterRPC, newSignedInContext } from './support';

/** Under 1024 px the order is a tab of its own. */
async function showOrder(m: Page, width: number): Promise<void> {
  if (width < 1024) {
    await m.getByRole('tab', { name: /^Ordem/ }).click();
  }
}

/** "Surpreso" is added to a line of the order and takes nothing from it (#1901): what the line had is read whole at every width. */
test('na ordem do mestre, "Surpreso" não corta o que a linha já dizia, nem com um nome longo', { tag: ['@RN-19', '@a11y'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
  const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
  const m = await master.newPage();
  const p = await player.newPage();
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `Linha surpresa ${Date.now()}`, true, true);
    const { campaignId } = table;
    const sheet = { basic: { hitPointsMax: 12, armorClass: 15, speedFt: 30, attackBonus: 4, damage: '1d6+2', description: '' } };
    const scout = await createCharacterRPC(m, campaignId, { kind: 'CHARACTER_KIND_STORY', name: 'Goblin Batedor 12', sheet });
    const { character } = (await scout.json()) as { character: { id: string } };
    let enc = await startEncounterRPC(m, table, [{ characterId: character.id, count: 1, hidden: false }]);
    await openSessionPage(m, campaignId);
    for (const name of ['Pensantus', 'Goblin Batedor 12']) {
      await m.getByTestId('surprise-card').locator(`label:has(input[aria-label="Surpreso: ${name}"])`).click();
    }
    for (const c of enc.combatants) {
      enc = await combatRPC(m, 'SubmitInitiative', { campaignId, encounterId: enc.id, combatantId: c.id, d20Face: c.label === 'Pensantus' ? 20 : 10 });
    }
    enc = await combatRPC(m, 'BeginCombat', { campaignId, encounterId: enc.id });
    await waitForEncounterRevision(m, enc);

    for (const width of [390, 768, 1280]) {
      await m.setViewportSize({ width, height: width < 768 ? 844 : 900 });
      await showOrder(m, width);
      for (const name of ['Pensantus', 'Goblin Batedor 12']) {
        const row = m.locator('.row:visible', { hasText: name }).first();
        await expect(row).toContainText('Surpreso');
        // Each text of the line: as wide inside as what is drawn.
        const cut = () => row.locator('.row__label, .row__sub *').evaluateAll((all) => all.filter((e) => e.clientWidth > 0 && e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent?.trim()));
        await expect.poll(cut, { message: `${name} a ${width} px` }).toEqual([]);
      }
    }
  } finally {
    await master.close();
    await player.close();
  }
});
