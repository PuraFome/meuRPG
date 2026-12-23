import { expect, type Browser, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';
import { summonCannon } from './cannon-support';
import { openOrderRow } from './combat-layout';
import { beginCreatureCombat, passTurnsTo, tableForCreatureCombat } from './creatures-combat-support';
import { sessionRoute } from './fog-support';
import { endOpenSessionRPC } from './live-session-support';
import { authStatePath } from './support';
import { expectScreenPasses } from './a11y-support';

// A creature that acts with its owner's bonus action (#874): its owner's page free and commanded, the master's "Ordem"
// with its row open and another player's order (the strip below 1280 px), at a phone, a tablet and a computer.
async function scanCommandedScreens(browser: Browser, colorScheme: 'light' | 'dark'): Promise<void> {
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste', 'E-mail Não Verificado'] as const).map((user) =>
      browser.newContext({ storageState: authStatePath(user), colorScheme, viewport: { width: 390, height: 844 } }),
    ),
  );
  const [m, p, t] = await Promise.all(contexts.map((c) => c.newPage()));
  let campaignId = '';
  const scanWidths = async (page: Page, screen: string, shown: () => Locator, open?: () => Promise<void>) => {
    for (const width of [390, 768, 1280]) {
      await page.setViewportSize({ width, height: width < 768 ? 844 : 800 });
      await open?.();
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
    });
    await passTurnsTo(m, campaignId, 'Sálvia');

    await p.goto(sessionRoute(campaignId));
    const tab = p.getByRole('tablist', { name: 'O que você joga' }).getByRole('tab', { name: /Canhão/ });
    await tab.click();
    await scanWidths(p, 'O canhão livre, na vez do dono', () => p.getByText('Andar ou atacar gasta a sua ação bônus.'));
    await p.getByRole('button', { name: 'Usar Sinal Luminoso: Canhão' }).click();
    await expect(tab).toContainText('Age agora');
    await scanWidths(p, 'O canhão comandado', () => p.getByRole('heading', { name: 'O Canhão age com a sua ação bônus' }));

    await m.goto(sessionRoute(campaignId));
    const line = () => m.locator('app-order-list').getByText('Age com a ação bônus de Sálvia');
    await scanWidths(m, 'A ordem do mestre, a linha do canhão aberta', line, () => openOrderRow(m, 'Canhão'));

    await t.goto(sessionRoute(campaignId));
    const other = () => t.locator('app-order-strip').getByText('Com Sálvia').or(t.locator('app-order-column').getByText('Age com a ação bônus de Sálvia'));
    await scanWidths(t, 'A ordem de outro jogador, com o canhão', () => other().filter({ visible: true }));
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
