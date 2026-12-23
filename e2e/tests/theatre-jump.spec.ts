import { expect, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { combatRPC, getEncounterRPC, passTurnsToAndWait } from './combat-support';
import { masterLog } from './combat-layout';
import { pickRadio } from './move-support';
import { waitForEncounterRevision } from './revision-support';
import { fallProneRPC, theatreTable, torenTurn } from './theatre-support';

// "Saltar" and the crawl in a combat without a map (#1170, #1164): the player's sheet and the master's "Movimento". Toren is Força
// 17 with 9,0 m: a long jump of 5,1 m with a running start and 2,6 m standing, a high one of 1,8 m and 0,9 m. The refusal of a stale
// screen is in the unit specs: a live screen reads the combat again before anyone can press.

async function openSpend(p: Page): Promise<void> {
  await p.getByRole('button', { name: 'Gastar movimento' }).first().click();
  await expect(p.getByRole('heading', { name: 'Gastar movimento' })).toBeVisible();
}

test('o jogador salta sem mapa: parado primeiro, os limites, a altura e a marca da queda, e o registro diz o salto', { tag: ['@MR-034', '@RN-25'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await theatreTable(browser, 'Salto sem mapa');
  const { m, p, campaignId } = t;
  try {
    await waitForEncounterRevision([m, p], await torenTurn(t));
    await openSpend(p);
    // "Andar" is the sheet of today, with the row over it.
    await expect(p.getByRole('radio', { name: 'Andar' })).toBeChecked();
    await expect(p.getByText('Em passos de 1,5 m')).toBeVisible();
    await pickRadio(p, 'Saltar');
    await expect(p.getByRole('radio', { name: 'Parado' })).toBeChecked();
    await expect(p.getByText('Até 2,6 m parado · em passos de 1,5 m')).toBeVisible();
    await p.getByRole('button', { name: 'Mais 1,5 m' }).click();
    await expect(p.getByText('Seu salto vai até 2,6 m parado.')).toBeVisible();
    await pickRadio(p, 'Com corrida');
    await expect(p.getByText('Até 5,1 m com corrida · em passos de 1,5 m')).toBeVisible();
    // The high jump starts at its maximum, and has no landing to mark.
    await pickRadio(p, 'Altura');
    await expect(p.getByRole('button', { name: 'Saltar 1,8 m para cima' })).toBeVisible();
    await expect(p.getByRole('checkbox', { name: 'Cai em terreno difícil' })).toHaveCount(0);
    // On a short phone the three choices, the number and "Depois restam" are all on screen.
    await p.setViewportSize({ width: 390, height: 640 });
    await pickRadio(p, 'Distância');
    await expect(p.locator('label', { hasText: 'Com corrida' })).toBeInViewport({ ratio: 1 });
    await expect(p.getByText('Depois restam')).toBeInViewport({ ratio: 1 });
    await p.setViewportSize({ width: 390, height: 844 });
    await p.getByRole('checkbox', { name: 'Cai em terreno difícil' }).check();
    await p.getByRole('button', { name: /^Saltar \d,\d\sm$/ }).click();
    await expect(p.getByRole('heading', { name: 'Gastar movimento' })).toHaveCount(0);
    await expect(await masterLog(m)).toContainText(/Toren saltou \d,\d\sm, com corrida e caiu em terreno difícil\. Acrobacia CD 10 ou cai Derrubado/);
    const toren = (await getEncounterRPC(p, campaignId)).combatants.find((c) => c.label === 'Toren') as unknown as { movementUsedDft: number };
    expect(toren.movementUsedDft).toBeGreaterThan(0);
  } finally {
    await t.done();
  }
});

test('derrubado sem mapa: rasteja pelo dobro, não salta e o motivo está no controle; o mestre não fica preso', { tag: ['@MR-034', '@RN-25'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await theatreTable(browser, 'Rastejando');
  const { m, p, campaignId } = t;
  try {
    await waitForEncounterRevision([m, p], await torenTurn(t));
    await fallProneRPC(t, 'Toren');
    await openSpend(p);
    const jump = p.getByRole('radio', { name: 'Saltar' });
    await expect(jump).toBeDisabled();
    await expect(jump).toHaveAccessibleDescription('Levante-se antes de saltar.');
    await expect(p.getByText('Rastejando: o dobro · em passos de 1,5 m')).toBeVisible();
    await expect(p.locator('.sum__row--after dd')).toHaveText('6,0 m');
    for (let i = 0; i < 2; i++) {
      await p.getByRole('button', { name: 'Mais 1,5 m' }).click();
    }
    await expect(p.getByRole('button', { name: 'Mais 1,5 m' })).toHaveAttribute('aria-disabled', 'true');
    await p.getByRole('button', { name: 'Cancelar' }).click();
    // The master's "Movimento" for Toren: the same crawl, and "Saltar" stays on, with the limit to read.
    const card = m.locator('app-master-spend');
    await expect(card.getByText('Rastejando: o dobro · em passos de 1,5 m')).toBeVisible();
    await pickRadio(card, 'Saltar');
    await expect(card.getByText('Limite do Toren: 2,6 m parado. Para você, vale o número que escolher.')).toBeVisible();
    // Past the limit, up to the movement left.
    for (let i = 0; i < 3; i++) {
      await card.getByRole('button', { name: 'Mais 1,5 m' }).click();
    }
    await card.getByRole('button', { name: 'Saltar', exact: true }).click();
    await expect(await masterLog(m)).toContainText('Toren saltou 6,0 m');
    await pickRadio(card, 'Andar');
    await card.getByRole('button', { name: 'Gastar movimento' }).click();
    await expect(await masterLog(m)).toContainText('Toren anda 1,5 m, gasta 3,0 m de movimento (rastejando)');
    const toren = (await getEncounterRPC(m, campaignId)).combatants.find((c) => c.label === 'Toren') as unknown as { movementLeftDft?: number };
    expect(toren.movementLeftDft ?? 0).toBe(0);
  } finally {
    await t.done();
  }
});

test('o movimento acaba antes do salto, e o mestre salta por uma criatura do bestiário pelo cartão dela', { tag: ['@MR-034', '@RN-25'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await theatreTable(browser, 'Salto curto');
  const { m, p, campaignId } = t;
  try {
    await waitForEncounterRevision([m, p], await torenTurn(t));
    await openSpend(p);
    for (let i = 0; i < 4; i++) {
      await p.getByRole('button', { name: 'Mais 1,5 m' }).click();
    }
    await p.getByRole('button', { name: /^Gastar 7,5/ }).click();
    await expect(p.getByRole('heading', { name: 'Gastar movimento' })).toHaveCount(0);
    // State 5: the movement ends before the jump's limit.
    await openSpend(p);
    await pickRadio(p, 'Saltar');
    await expect(p.getByText('Só restam 1,5 m.')).toBeVisible();
    await expect(p.getByRole('button', { name: 'Mais 1,5 m' })).toHaveAttribute('aria-disabled', 'true');
    await p.getByRole('button', { name: 'Cancelar' }).click();
    // A wolf of the bestiary joins (the seed's Goblin is a basic sheet with no Strength, so no jump): on its turn, the
    // master's own NPC has "Saltar" on its card.
    const now = await getEncounterRPC(m, campaignId);
    await combatRPC(m, 'AddMonsters', { campaignId, encounterId: now.id, creatureKey: 'monster:wolf', count: 1, name: 'Lobo', hidden: false });
    await passTurnsToAndWait(m, campaignId, 'Lobo', [m, p]);
    const card = m.locator('app-master-spend');
    await pickRadio(card, 'Saltar');
    await expect(card.getByText(/^Limite do Lobo: .* parado\. Para você, vale o número que escolher\.$/)).toBeVisible();
    await card.getByRole('button', { name: 'Saltar', exact: true }).click();
    await expect(await masterLog(m)).toContainText(/Lobo saltou \d,\d\sm/);
  } finally {
    await t.done();
  }
});
