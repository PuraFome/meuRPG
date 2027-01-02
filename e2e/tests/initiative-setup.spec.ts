import { expect, type Browser, type Locator } from '@playwright/test';
import { test } from './diagnostics';

import { startEncounterRPC, tableForCombat } from './combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { authStatePath, boxOf, pensantus } from './support';

// The master's initiative list before the combat begins (#1676): the two buttons of a player who has not rolled are
// whole and readable at every width, with the longest name too.

const NAME = 'Aurélio Vento-do-Cansaço';

type Box = { x: number; y: number; width: number; height: number };

/** Whether two boxes share an area. Glyphs may reach a little past their line, so up to 3px of height is not one. */
const overlap = (a: Box, b: Box): boolean =>
  Math.min(a.x + a.width, b.x + b.width) - Math.max(a.x, b.x) > 1 && Math.min(a.y + a.height, b.y + b.height) - Math.max(a.y, b.y) > 3;
const anyOverlap = (some: Box[], others: Box[]): boolean => some.some((a) => others.some((b) => overlap(a, b)));
/** Nothing of the boxes sticks out of the frame sideways. */
const within = (boxes: Box[], frame: Box): boolean => boxes.every((b) => b.x >= frame.x - 1 && b.x + b.width <= frame.x + frame.width + 1);
/** Nor above or below it, with the same 3px of height a line may reach past. */
const withinHeight = (boxes: Box[], frame: Box): boolean => boxes.every((b) => b.y >= frame.y - 3 && b.y + b.height <= frame.y + frame.height + 3);

/** The rectangles the element's words take on screen. */
const textBoxes = (el: Locator): Promise<Box[]> =>
  el.evaluate((e) => {
    const range = document.createRange();
    range.selectNodeContents(e);
    return [...range.getClientRects()].filter((r) => r.width > 0 && r.height > 0).map(({ x, y, width, height }) => ({ x, y, width, height }));
  });

/** The words of a button, as drawn. The button's 48px touch target is not part of them. */
const labelBoxes = (button: Locator): Promise<Box[]> => textBoxes(button.locator('.mdc-button__label'));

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
      const named = [await boxOf(name)];
      const frame = await boxOf(formula);
      const sum = await textBoxes(formula);
      const buttons = [await boxOf(roll), await boxOf(type)];
      const words = [await labelBoxes(roll), await labelBoxes(type)];
      // Soft, so that every width says what fails in it.
      expect.soft(anyOverlap([buttons[0]], [buttons[1]]), `um botão sobre o outro ${where}`).toBe(false);
      expect.soft(anyOverlap(words[0], [...words[1], buttons[1]]), `o texto de "Rolar por" sobre o outro botão ${where}`).toBe(false);
      expect.soft(anyOverlap(words[1], [buttons[0]]), `o texto de "Digitar" sobre o outro botão ${where}`).toBe(false);
      expect.soft(within(sum, frame), `a rolagem inteira ${where}`).toBe(true);
      expect.soft(anyOverlap(sum, named), `a rolagem sobre o nome ${where}`).toBe(false);
      for (const [i, own] of words.entries()) {
        const which = i === 0 ? 'Rolar por' : 'Digitar';
        expect.soft(anyOverlap([buttons[i], ...own], sum), `"${which}" sobre a rolagem ${where}`).toBe(false);
        expect.soft(anyOverlap([buttons[i], ...own], named), `"${which}" sobre o nome ${where}`).toBe(false);
        expect.soft(buttons[i].height, `"${which}" com 44px ou mais ${where}`).toBeGreaterThanOrEqual(44);
        expect.soft(within(own, buttons[i]), `o texto de "${which}" inteiro ${where}`).toBe(true);
        expect.soft(withinHeight(own, buttons[i]), `o texto de "${which}" inteiro por cima e por baixo ${where}`).toBe(true);
      }
      expect.soft(within([...named, ...sum, ...buttons, ...words.flat()], await boxOf(row)), `nada sai da linha ${where}`).toBe(true);
      expect.soft(await m.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `sem rolagem lateral ${where}`).toBe(true);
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
