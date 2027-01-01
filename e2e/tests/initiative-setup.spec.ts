import { expect, type Browser, type Locator } from '@playwright/test';
import { test } from './diagnostics';

import { startEncounterRPC, tableForCombat } from './combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { authStatePath, boxOf, pensantus } from './support';

// The master's initiative list before the combat begins (#1676): the two buttons of a player who has not rolled are
// whole and readable at every width, with the longest name too.

const NAME = 'Aurélio Vento-do-Cansaço';

/** Whether two boxes share any area. */
const overlap = (a: Box, b: Box): boolean => a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;
type Box = { x: number; y: number; width: number; height: number };

/** The button's words are inside its own box, none of them cut. The button's 48px touch target may stick out of it. */
const wholeLabel = (button: Locator): Promise<boolean> =>
  button.evaluate((b) => {
    const label = b.querySelector('.mdc-button__label') ?? b;
    const range = document.createRange();
    range.selectNodeContents(label);
    const frame = b.getBoundingClientRect();
    return [...range.getClientRects()].every(
      (r) => r.left >= frame.left - 1 && r.right <= frame.right + 1 && r.top >= frame.top - 1 && r.bottom <= frame.bottom + 1,
    );
  });

/** Nothing of the element is cut off sideways or below. */
const whole = (el: Locator): Promise<boolean> => el.evaluate((e) => e.scrollWidth <= e.clientWidth && e.scrollHeight <= e.clientHeight);

async function checkSetupButtons(browser: Browser): Promise<void> {
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), viewport: { width: 1280, height: 900 } });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste') });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `Botões da iniciativa ${Date.now()}`, true, false, { build: { ...pensantus, name: NAME } });
    campaignId = table.campaignId;
    await startEncounterRPC(m, table, [{ characterId: table.goblinId, count: 2 }]);
    await openSessionPage(m, campaignId);

    const row = m.locator('app-initiative-setup .row', { hasText: NAME });
    const roll = row.getByRole('button', { name: `Rolar por ${NAME}` });
    const type = row.getByRole('button', { name: 'Digitar pelo jogador' });
    const formula = row.locator('.row__formula');
    const name = row.locator('.row__name');
    // At 768 and 820 the list itself is between 600 and 760px wide, where the buttons take a line of their own.
    for (const width of [768, 820, 1280, 1366, 1440]) {
      const where = `(${width}px)`;
      await m.setViewportSize({ width, height: 900 });
      await expect(roll).toBeVisible();
      const boxes = [await boxOf(roll), await boxOf(type)];
      const sum = await boxOf(formula);
      const named = await boxOf(name);
      expect(overlap(boxes[0], boxes[1]), `um botão sobre o outro ${where}`).toBe(false);
      expect(overlap(sum, named), `a rolagem sobre o nome ${where}`).toBe(false);
      expect(await whole(formula), `a rolagem inteira ${where}`).toBe(true);
      for (const [i, button] of [roll, type].entries()) {
        expect(overlap(boxes[i], sum), `um botão sobre a rolagem ${where}`).toBe(false);
        expect(boxes[i].height, `um botão de 44px ou mais ${where}`).toBeGreaterThanOrEqual(44);
        expect(overlap(boxes[i], named), `um botão sobre o nome ${where}`).toBe(false);
        expect(await wholeLabel(button), `o texto do botão inteiro ${where}`).toBe(true);
      }
      expect(await whole(row), `nada sai da linha ${where}`).toBe(true);
      expect(await m.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `sem rolagem lateral ${where}`).toBe(true);
    }
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

test('os botões de quem falta rolar ficam inteiros na iniciativa do mestre, em 768, 820, 1280, 1366 e 1440px', { tag: ['@MR-013', '@RN-19'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await checkSetupButtons(browser);
});
