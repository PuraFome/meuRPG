import { expect, type Browser, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';
import { summonCannon } from './cannon-support';
import { openOrderRow } from './combat-layout';
import { combatRPC, type Encounter, getEncounterRPC } from './combat-support';
import { beginCreatureCombat, floorAt, passTurnsTo, tableForCreatureCombat } from './creatures-combat-support';
import { sessionRoute } from './fog-support';
import { endOpenSessionRPC } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { authStatePath } from './support';
import { expectScreenPasses } from './a11y-support';

// A free floor square of the cave at least `squares` away from the combatant.
function squareFarFrom(enc: Encounter, label: string, squares: number): { col: number; row: number } {
  const from = enc.combatants.find((c) => c.label === label)!;
  for (let col = 0; col < enc.gridColumns; col++) {
    for (let row = 0; row < enc.gridRows; row++) {
      const away = Math.max(Math.abs(col - (from.col ?? 0)), Math.abs(row - (from.row ?? 0)));
      if (away >= squares && floorAt(col, row) && !enc.combatants.some((c) => (c.col ?? 0) === col && (c.row ?? 0) === row)) {
        return { col, row };
      }
    }
  }
  throw new Error(`no floor square ${squares} away from ${label}`);
}

// On a phone the creature's bar stands above the session's pinned tabs: its button is whole over them and takes the tap.
async function expectBarAboveTabs(page: Page): Promise<void> {
  await page.evaluate(() => window.scrollTo(0, 0));
  const end = page.locator('app-creature-bar').getByRole('button', { name: 'Encerrar turno' });
  const nav = page.getByRole('navigation', { name: 'Seções da sessão' });
  await expect(end).toBeVisible();
  await expect(nav).toBeVisible();
  const [button, tabs] = await Promise.all([end.boundingBox(), nav.boundingBox()]);
  expect(button!.y + button!.height).toBeLessThanOrEqual(tabs!.y);
  const takesTap = await end.evaluate((el) => {
    const r = el.getBoundingClientRect();
    return el.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2));
  });
  expect(takesTap, 'the element at the button\'s centre belongs to the button').toBeTruthy();
}

// A creature that acts with its owner's bonus action (#874): the master's "Ordem de iniciativa" with the creature under its
// owner, the owner's tab with the row that opens the creature, the creature's page free and commanded, the master's "Ordem"
// with its row open, another player's order (the strip below 1280 px), the master acting for the owner with the warning on
// screen and the notice of the creature at 0 PV, at a phone, a tablet and a computer.
async function scanCommandedScreens(browser: Browser, colorScheme: 'light' | 'dark'): Promise<void> {
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste', 'E-mail Não Verificado'] as const).map((user) =>
      browser.newContext({ storageState: authStatePath(user), colorScheme, viewport: { width: 390, height: 844 } }),
    ),
  );
  const [m, p, t] = await Promise.all(contexts.map((c) => c.newPage()));
  let campaignId = '';
  const scanWidths = async (page: Page, screen: string, shown: () => Locator, open?: (width: number) => Promise<void>) => {
    for (const width of [390, 768, 1280]) {
      await page.setViewportSize({ width, height: width < 768 ? 844 : 800 });
      await open?.(width);
      await expect(shown()).toBeVisible();
      await expectScreenPasses(page, `${screen} (${colorScheme}, ${width}px)`);
    }
    await page.setViewportSize({ width: 390, height: 844 });
  };
  try {
    await Promise.all([m.goto('/'), p.goto('/'), t.goto('/')]);
    const table = await tableForCreatureCombat(m, p, t, `Acessibilidade canhão ${Date.now()}`);
    campaignId = table.campaignId;
    await summonCannon(m, p, campaignId, table.heroId);
    await beginCreatureCombat(m, table, { Sálvia: p, Toren: t }, { Sálvia: 20, Toren: 12, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 3 }, {
      'Canhão': [6, 8],
      'Capitão Goblin': [21, 3],
      'Goblin 1': [18, 5],
      'Goblin 2': [20, 7],
    }, async () => {
      await m.goto(sessionRoute(campaignId));
      await scanWidths(m, 'A iniciativa do mestre, o canhão com a dona', () => m.locator('app-initiative-setup').getByText(/ação bônus de Sálvia/));
    });
    await passTurnsTo(m, campaignId, 'Sálvia');

    await p.goto(sessionRoute(campaignId));
    const tab = p.getByRole('tablist', { name: 'O que você joga' }).getByRole('tab', { name: /Canhão/ });
    await scanWidths(p, 'A aba da dona, a linha que abre o canhão', () => p.getByRole('button', { name: 'Abrir a aba do Canhão' }), async () => {
      await p.getByRole('tab', { name: /^Druida/ }).click();
    });
    await tab.click();
    await expectBarAboveTabs(p);
    await scanWidths(p, 'O canhão livre, na vez do dono', () => p.getByText('Andar ou atacar gasta a sua ação bônus.'));
    await p.getByRole('button', { name: 'Usar Sinal Luminoso: Canhão' }).click();
    await expect(tab).toContainText('Age agora');
    await scanWidths(p, 'O canhão comandado', () => p.getByRole('heading', { name: 'O Canhão age com a sua ação bônus' }));

    await m.goto(sessionRoute(campaignId));
    const line = () => m.locator('app-order-list').getByRole('listitem').filter({ hasText: 'Age com a ação bônus de Sálvia' });
    await scanWidths(m, 'A ordem do mestre, a linha do canhão aberta', () => line().getByRole('button', { name: /^Condições/ }), async (width) => {
      // From 1280 px the order is a column with no tab: the row opens in the layout that is scanned.
      await expect(m.getByRole('tab', { name: /^Ordem/ })).toBeVisible({ visible: width < 1280 });
      await openOrderRow(m, 'Canhão');
    });

    await t.goto(sessionRoute(campaignId));
    const other = () => t.locator('app-order-strip').getByText('Com Sálvia').or(t.locator('app-order-column').getByText('Age com a ação bônus de Sálvia'));
    await scanWidths(t, 'A ordem de outro jogador, com o canhão', () => other().filter({ visible: true }));

    // The next turn of Sálvia, with the cannon past its 18 m: the master who acts for her is warned, not refused.
    const given = await getEncounterRPC(m, campaignId);
    await combatRPC(m, 'EndTurn', { campaignId, encounterId: given.id, expectedCombatantId: given.currentCombatantId, discardPendingDamage: true });
    const enc = await passTurnsTo(m, campaignId, 'Sálvia');
    const far = squareFarFrom(enc, 'Sálvia', 13);
    const cannonId = enc.combatants.find((c) => c.label === 'Canhão')!.id;
    await combatRPC(m, 'MoveCombatant', { campaignId, encounterId: enc.id, combatantId: cannonId, ...far, forced: true });
    await m.setViewportSize({ width: 390, height: 844 });
    await m.goto(sessionRoute(campaignId));
    await m.getByRole('button', { name: 'Agir por Sálvia' }).click();
    await m.getByRole('tablist', { name: 'O que Sálvia joga' }).getByRole('tab', { name: /Canhão/ }).click();
    await m.getByRole('button', { name: 'Usar Sinal Luminoso: Canhão' }).click();
    await scanWidths(m, 'O mestre age pela dona, com o aviso do canhão', () => m.getByRole('button', { name: 'Fazer mesmo assim' }));

    // The master's hand takes the cannon to 0 PV: its owner, with the page open, is told it left the combat.
    const fallen = await combatRPC(m, 'AdjustCombatantHitPoints', { campaignId, encounterId: enc.id, combatantId: cannonId, idempotencyKey: crypto.randomUUID(), damage: 25 });
    await waitForEncounterRevision(p, fallen);
    await scanWidths(p, 'O canhão a 0 PV, o aviso da dona', () => p.getByText('O Canhão chegou a 0 PV e saiu do combate.'));
    await p.getByRole('button', { name: 'Entendi' }).click();
    await expect(p.getByText('O Canhão chegou a 0 PV e saiu do combate.')).toHaveCount(0);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await Promise.all(contexts.map((c) => c.close()));
  }
}

for (const [colorScheme, theme] of [['light', 'claro'], ['dark', 'escuro']] as const) {
  test(`a criatura comandada pela ação bônus passa no axe e nas conferências de layout no tema ${theme}`, { tag: ['@a11y', '@MR-037'] }, async ({ browser }) => {
    test.setTimeout(360_000);
    await scanCommandedScreens(browser, colorScheme);
  });
}
