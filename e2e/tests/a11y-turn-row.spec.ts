import { type Browser } from '@playwright/test';

import { expectScreenPasses, sizeOf } from './a11y-support';
import { test } from './diagnostics';
import { expectFirst, expectHeld, list, longFight } from './turn-row-support';

// The row of the turn held at the edge of the order (#1906), through axe and the layout checks.

async function scanHeld(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const t = await longFight(browser, 'Acessibilidade linha da vez', sizeOf(width), colorScheme);
  const where = `(${colorScheme}, ${width}px)`;
  const phone = width < 1024;
  try {
    await t.passTo(phone ? 'Goblin 11' : 'Goblin 13');
    if (phone) {
      await t.m.getByRole('tab', { name: /^Ordem/ }).click();
      await t.m.evaluate(() => window.scrollTo(0, 0));
    } else {
      // The list has followed before the hand takes it.
      await expectFirst(t.m, 'Goblin 12');
      await list(t.m).evaluate((element) => (element.scrollTop = 0));
    }
    await expectHeld(t.m, 'bottom');
    await expectScreenPasses(t.m, `Ordem com a linha da vez presa ${where}`);
  } finally {
    await t.done();
  }
}

for (const [scheme, width] of [['light', 1280], ['light', 390], ['dark', 1280], ['dark', 390]] as const) {
  const theme = `no tema ${scheme === 'light' ? 'claro' : 'escuro'}, em ${width}px`;
  test(`a linha da vez presa na ordem passa no axe e no layout ${theme}`, { tag: ['@a11y', '@MR-013'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanHeld(browser, scheme, width);
  });
}
