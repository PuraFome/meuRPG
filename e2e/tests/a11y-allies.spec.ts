import { expect, type Browser, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { expectScreenPasses, sizeOf } from './a11y-support';
import { combatRPC, tableForCombat } from './combat-support';
import { fightTable, joinRPC, latePlayer } from './fight-goes-on-support';
import { clickStartCombat, endOpenSessionRPC, openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { authStatePath } from './support';

// "Aliado" (#1683), who has no square (#1683) and the band of hidden creatures (#1905), through axe and the layout checks.

/** A tab of the phone's combat screen; a wider screen has it all at once. */
async function phoneTab(page: Page, width: number, name: 'Ordem' | 'Mapa'): Promise<void> {
  if (width < 1024) {
    await page.getByRole('tab', { name: new RegExp(`^${name}`) }).click();
  }
}

/** "Iniciar combate" with an ally ticked, and the initiative screen with who has no square. */
async function scanStart(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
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
    const table = await tableForCombat(m, p, `Acessibilidade aliado ${Date.now()}`);
    campaignId = table.campaignId;
    await openSessionPage(m, campaignId);
    await clickStartCombat(m);
    const dialog = m.getByRole('dialog', { name: 'Iniciar combate' });
    // Two goblins: the fixture's captain has a token on the map already.
    await dialog.getByRole('button', { name: 'Mais um Goblin', exact: true }).click();
    await dialog.getByRole('button', { name: 'Mais um Goblin', exact: true }).click();
    await dialog.getByRole('checkbox', { name: 'Aliado: Goblin', exact: true }).check();
    await expect(dialog.getByText('Luta do lado do grupo.')).toBeVisible();
    await expectScreenPasses(m, `Iniciar combate, um aliado marcado ${where}`);
    await dialog.getByRole('button', { name: 'Iniciar combate' }).click();
    await expect(dialog).toBeHidden();
    await expect(m.getByText('2 ainda sem quadrado no mapa.')).toBeVisible();
    await expect(m.getByRole('button', { name: 'Colocar os 2 agora' })).toBeVisible();
    await expectScreenPasses(m, `Iniciativa, aliado e quem está sem quadrado ${where}`);
  } finally {
    await endOpenSessionRPC(m, campaignId).catch(() => undefined);
    await master.close();
    await player.close();
  }
}

/** A running fight: the band, its menu, the line after it, and a late character with no square. */
async function scanRunning(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const t = await fightTable(browser, 'Acessibilidade escondidos', { colorScheme, viewport: sizeOf(width) });
  const where = `(${colorScheme}, ${width}px)`;
  const { m, campaignId } = t;
  let closeLate: (() => Promise<void>) | undefined;
  try {
    let enc = t.enc;
    for (const c of enc.combatants.filter((c) => c.label.includes('Goblin'))) {
      enc = await combatRPC(m, 'SetCombatantHidden', { campaignId, encounterId: enc.id, combatantId: c.id, hidden: true });
    }
    await openSessionPage(m, campaignId);
    await waitForEncounterRevision([m], enc);
    await phoneTab(m, width, 'Ordem');
    await expect(m.getByText('3 escondidos')).toBeVisible();
    await expectScreenPasses(m, `Ordem com escondidos ${where}`);
    await m.getByRole('button', { name: 'Revelar aos jogadores', exact: true }).click();
    await expect(m.getByRole('menuitem', { name: 'Todos os escondidos 3' })).toBeVisible();
    await expectScreenPasses(m, `Menu de revelar ${where}`);
    await m.getByRole('menuitem', { name: /^Goblin 1 e 2/ }).click();
    await expect(m.getByRole('button', { name: 'Esconder de novo Goblin 1 e 2' })).toBeVisible();
    await expectScreenPasses(m, `Depois de revelar ${where}`);

    const late = await latePlayer(browser, t, { colorScheme });
    closeLate = late.close;
    const joined = await joinRPC(t, late.characterId);
    await waitForEncounterRevision([m], joined);
    await phoneTab(m, width, 'Mapa');
    await expect(m.getByText('Brisa está sem quadrado no mapa.')).toBeVisible();
    await expectScreenPasses(m, `Personagem sem quadrado no combate ${where}`);
  } finally {
    await closeLate?.();
    await t.done();
  }
}

for (const [scheme, width] of [['light', 1280], ['light', 390], ['dark', 1280], ['dark', 390]] as const) {
  const theme = `no tema ${scheme === 'light' ? 'claro' : 'escuro'}, em ${width}px`;
  test(`o aliado e o aviso de quem está sem quadrado passam no axe e no layout ${theme}`, { tag: ['@a11y', '@MR-013'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await scanStart(browser, scheme, width);
  });
  test(`a faixa dos escondidos e o aviso no combate passam no axe e no layout ${theme}`, { tag: ['@a11y', '@MR-013'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanRunning(browser, scheme, width);
  });
}
