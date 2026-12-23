import { expect, type Browser, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { combatRPC, getEncounterRPC, passTurnsTo } from './combat-support';
import { beginCreatureCombat, sessionRoute, tableForCreatureCombat, tapCaveSquare } from './creatures-combat-support';
import { endOpenSessionRPC } from './live-session-support';
import { pickRadio } from './move-support';
import { newSignedInContext } from './support';

// "A pé" or "Voando" and prone on a map (#1229, #1164). The creature with both speeds is Pensantus's familiar, the raven
// Nanquim (3,0 m on foot, 15,0 m flying), for the player's "Mover" page and for the master's map head: the SRD's bestiary
// joins with no fly speed and no SRD race flies. Toren is the prone creature that only walks.

async function flyingTable(browser: Browser, name: string) {
  const mc = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 1000 } });
  const pc = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
  const tc = await newSignedInContext(browser, 'E-mail Não Verificado', { viewport: { width: 390, height: 844 } });
  const [m, p, t] = [await mc.newPage(), await pc.newPage(), await tc.newPage()];
  for (const page of [m, p, t]) {
    await page.goto('/');
  }
  const table = await tableForCreatureCombat(m, p, t, `${name} ${Date.now()}`, { hero: 'pensantus', nanquim: true });
  await beginCreatureCombat(m, table, { Pensantus: p, Toren: t, Nanquim: p }, { Nanquim: 20, Toren: 15, Pensantus: 9, 'Capitão Goblin': 2, 'Goblin 1': 2, 'Goblin 2': 2 });
  return {
    m,
    p,
    t,
    campaignId: table.campaignId,
    done: async () => {
      await endOpenSessionRPC(m, table.campaignId);
      await Promise.all([mc.close(), pc.close(), tc.close()]);
    },
  };
}

/** Taps the raven's own square, read from the encounter (col and row are zero-based, and a zero is left out of the JSON). */
async function tapNanquim(p: Page, campaignId: string): Promise<void> {
  const at = await nanquim(p, campaignId);
  await tapCaveSquare(p, at.col ?? 0, at.row ?? 0);
}

const nanquim = async (page: Page, campaignId: string) =>
  (await getEncounterRPC(page, campaignId)).combatants.find((c) => c.label === 'Nanquim') as unknown as { col?: number; row?: number; airborne?: boolean; movementUsedDft?: number };

test('quem anda e voa escolhe na página Mover, pousa no próprio quadrado, e o mestre escolhe no cabeçalho do mapa', { tag: ['@MR-034', '@MR-037'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await flyingTable(browser, 'A pé ou voando');
  const { m, p, campaignId } = t;
  try {
    await p.goto(sessionRoute(campaignId));
    await m.goto(sessionRoute(campaignId));
    // The master's head: the choice with the creature's name, with "Alcance" off.
    const head = m.getByRole('radiogroup', { name: 'Nanquim: a pé ou voando' });
    await expect(head).toBeVisible();
    await expect(head.getByRole('radio', { name: 'Voando · 15,0 m' })).toBeChecked();
    await expect(m.getByRole('checkbox', { name: /^Alcance d/ })).not.toBeChecked();

    await p.getByRole('button', { name: 'Mover o Nanquim' }).click();
    await expect(p.getByRole('heading', { name: 'Mover Nanquim' })).toBeVisible();
    const ways = p.getByRole('radiogroup', { name: 'A pé ou voando' });
    await expect(ways.getByRole('radio', { name: 'Voando · 15,0 m' })).toBeChecked();
    await expect(ways.getByRole('radio', { name: 'A pé · 3,0 m' })).not.toBeChecked();
    // No jump in the air, and the own square is refused while flying.
    await expect(p.getByRole('radiogroup', { name: 'Como se mover' })).toHaveCount(0);
    await tapNanquim(p, campaignId);
    await expect(p.getByRole('alert').filter({ hasText: 'Você já está aqui' })).toBeVisible();
    // Choosing alone changes nothing on the server.
    await pickRadio(ways, 'A pé');
    await expect(p.getByRole('radiogroup', { name: 'Como se mover' })).toBeVisible();
    expect((await nanquim(p, campaignId)).airborne).toBe(true);
    await tapNanquim(p, campaignId);
    const card = p.getByRole('status').filter({ hasText: 'Mover 0,0 m' });
    await expect(card).toContainText('A pé. Depois restam 3,0 m.');
    await expect(p.locator('label', { hasText: 'A pé' })).toBeInViewport({ ratio: 1 });
    await p.getByRole('button', { name: 'Mover para cá' }).click();
    await expect(p.getByRole('heading', { name: 'Mover Nanquim' })).toHaveCount(0);
    const landed = await nanquim(p, campaignId);
    expect(landed.airborne ?? false).toBe(false);
    expect(landed.movementUsedDft ?? 0).toBe(0);
    // The page opens on where the creature is now.
    await p.getByRole('button', { name: 'Mover o Nanquim' }).click();
    await expect(ways.getByRole('radio', { name: 'A pé · 3,0 m' })).toBeChecked();

    // Prone on the ground: "Voando" and "Saltar" are off with one reason.
    const now = await getEncounterRPC(m, campaignId);
    const id = now.combatants.find((c) => c.label === 'Nanquim')!.id;
    await combatRPC(m, 'SetCombatantConditions', { campaignId, encounterId: now.id, combatantId: id, conditions: { keys: ['condition:prone'] } });
    const flying = ways.getByRole('radio', { name: /^Voando/ });
    await expect(flying).toBeDisabled();
    await expect(flying).toHaveAccessibleDescription('Levante-se antes de saltar ou voar.');
    await expect(p.getByRole('radio', { name: 'Saltar' })).toBeDisabled();
    await expect(p.getByText('Levante-se antes de saltar ou voar.')).toBeInViewport({ ratio: 1 });
    // The master's choice is never held back.
    await expect(head.getByRole('radio', { name: /^Voando/ })).toBeEnabled();
  } finally {
    await t.done();
  }
});

test('derrubado que só anda: Saltar desligado com o motivo, sem escolha de voo', { tag: ['@MR-034'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await flyingTable(browser, 'Derrubado no mapa');
  const { m, campaignId } = t;
  const toren = t.t;
  try {
    await passTurnsTo(m, campaignId, 'Toren');
    const now = await getEncounterRPC(m, campaignId);
    const id = now.combatants.find((c) => c.label === 'Toren')!.id;
    await combatRPC(m, 'SetCombatantConditions', { campaignId, encounterId: now.id, combatantId: id, conditions: { keys: ['condition:prone'] } });
    await toren.goto(sessionRoute(campaignId));
    await toren.getByRole('button', { name: 'Mover', exact: true }).first().click();
    await expect(toren.getByRole('heading', { name: 'Mover Toren' })).toBeVisible();
    await expect(toren.getByRole('radiogroup', { name: 'A pé ou voando' })).toHaveCount(0);
    const jump = toren.getByRole('radio', { name: 'Saltar' });
    await expect(jump).toBeDisabled();
    await expect(jump).toHaveAccessibleDescription('Levante-se antes de saltar.');
  } finally {
    await t.done();
  }
});
