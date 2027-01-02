import { expect, type Browser } from '@playwright/test';
import { test } from './diagnostics';

import { expectScreenPasses } from './a11y-support';
import { openSessionPage } from './live-session-support';
import { movingTable, tapSquare } from './move-support';
import { proneRPC } from './move-ways-support';

// The page "Mover" (#2055): with nothing chosen and with a square chosen, on a tall and a short phone, a tablet and a laptop.

const faces = { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 };

const viewports = [
  { width: 390, height: 844 },
  { width: 390, height: 640 },
  { width: 768, height: 1024 },
  { width: 1280, height: 900 },
];

async function scan(browser: Browser, colorScheme: 'light' | 'dark', viewport: { width: number; height: number }): Promise<void> {
  const where = `(${colorScheme}, ${viewport.width}x${viewport.height})`;
  const t = await movingTable(browser, 'Acessibilidade Mover', faces, { viewport, colorScheme });
  try {
    await openSessionPage(t.p, t.campaignId);
    await t.p.getByRole('button', { name: 'Mover', exact: true }).click();
    await expect(t.p.getByText('Toque num quadrado destacado', { exact: true })).toBeVisible();
    await expectScreenPasses(t.p, `"Mover" sem escolha ${where}`);
    await tapSquare(t.p, 6, 7);
    await expect(t.p.getByRole('button', { name: 'Mover para cá' })).toBeEnabled();
    await expectScreenPasses(t.p, `"Mover" com um quadrado escolhido ${where}`);
  } finally {
    await t.done().catch(() => undefined);
  }
}

for (const colorScheme of ['light', 'dark'] as const) {
  for (const viewport of viewports) {
    test(`a11y: "Mover" (${colorScheme}, ${viewport.width}x${viewport.height})`, { tag: ['@MR-034'] }, async ({ browser }) => {
      test.setTimeout(180_000);
      await scan(browser, colorScheme, viewport);
    });
  }
}

for (const colorScheme of ['light', 'dark'] as const) {
  for (const viewport of viewports.slice(0, 2)) {
    test(`a11y: "Mover" caído (${colorScheme}, ${viewport.width}x${viewport.height})`, { tag: ['@MR-034', '@RN-21'] }, async ({ browser }) => {
      test.setTimeout(180_000);
      const t = await movingTable(browser, 'Acessibilidade caído', faces, { viewport, colorScheme });
      try {
        await openSessionPage(t.p, t.campaignId);
        await proneRPC(t.m, t.campaignId, 'Pensantus');
        await t.p.getByRole('button', { name: 'Mover', exact: true }).click();
        await expect(t.p.getByRole('button', { name: 'Levantar-se', exact: true })).toBeVisible();
        await expectScreenPasses(t.p, `"Mover" caído (${colorScheme}, ${viewport.width}x${viewport.height})`);
      } finally {
        await t.done().catch(() => undefined);
      }
    });
  }
}
