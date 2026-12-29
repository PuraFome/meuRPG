import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { combatRPC, startEncounterRPC } from './combat-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { openActionTab, viaTargetList } from './support';
import { turnTable } from './turn-table-support';

// What was opened in a fight ends with it: nothing of the last one stands over the next.

test('a ficha de ataque do combate que acabou não cobre a iniciativa do próximo', { tag: ['@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, p, table, campaignId, encounter, done } = await turnTable(browser, 'Ficha do último combate', { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
  try {
    await openSessionPage(p, campaignId);
    await openActionTab(p, 'Ataques');
    await p.getByRole('region', { name: 'O que você pode fazer' }).getByRole('button', { name: /^Atacar com Raio de Fogo/ }).click();
    const sheet = p.getByRole('dialog', { name: /Atacar com Raio de Fogo/ });
    await viaTargetList(p, sheet);
    await expect(sheet.locator('label', { hasText: 'Goblin 1' })).toBeVisible();

    await combatRPC(m, 'EndEncounter', { campaignId, encounterId: encounter.id });
    const next = await startEncounterRPC(m, table, [{ characterId: table.goblinId, count: 1, hidden: false }], 'Outra emboscada');
    await waitForEncounterRevision(p, next, 'the next fight');

    await expect(p.getByRole('heading', { name: 'Role a iniciativa' })).toBeVisible();
    await expect(p.getByRole('dialog')).toHaveCount(0);
    // On top: the roll takes the press.
    await p.getByRole('button', { name: /Digitar/ }).first().click({ timeout: 5_000 });
  } finally {
    await done();
  }
});
