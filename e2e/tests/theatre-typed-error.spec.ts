import { expect, type Locator } from '@playwright/test';
import { test } from './diagnostics';

import { openLongShotTyping } from './theatre-support';

// A wrong number typed on a short phone (RN-25): the error text fits under its field, above the buttons at the
// foot, the sheet never scrolls sideways, and the box of the total keeps its size.

/** The parts of the sheet that scroll and have more to show on the side. */
function scrollingSideways(sheet: Locator): Promise<string[]> {
  return sheet.evaluate((root) =>
    [root, ...root.querySelectorAll('*')]
      .filter((el) => ['auto', 'scroll'].includes(getComputedStyle(el).overflowX))
      .filter((el) => el.scrollWidth > el.clientWidth)
      .map((el) => `${el.tagName}.${el.className}: ${el.scrollWidth} > ${el.clientWidth}`),
  );
}

test(
  'sem mapa, num celular curto, um número errado nos d20 cabe sem rolar de lado e o total não encolhe',
  { tag: ['@MR-025', '@RN-25'] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const { sheet, done } = await openLongShotTyping(browser, 'Número errado no celular curto');
    try {
      const fields = sheet.getByRole('textbox');
      const total = sheet.getByRole('status').filter({ hasText: 'O total aparece' });
      const errors = sheet.getByText('Digite um número de 1 a 20');
      const empty = (await total.boundingBox())!;

      for (const [typed, wrong] of [
        [['14', '99'], 1],
        [['0', '99'], 2],
      ] as const) {
        await fields.nth(0).fill(typed[0]);
        await fields.nth(1).fill(typed[1]);
        await expect(errors).toHaveCount(wrong);
        expect(await scrollingSideways(sheet), `${wrong} wrong`).toEqual([]);
        const box = (await total.boundingBox())!;
        expect([box.width, box.height], `${wrong} wrong`).toEqual([empty.width, empty.height]);
        // Without scrolling: each error text and the total are whole, above "Confirmar".
        const confirm = sheet.getByRole('button', { name: /^Confirmar/ });
        for (const shown of [...(await errors.all()), total]) {
          await expect(shown).toBeInViewport({ ratio: 1 });
          await expect
            .poll(async () => {
              const above = (await shown.boundingBox())!;
              return above.y + above.height - (await confirm.boundingBox())!.y;
            })
            .toBeLessThanOrEqual(0);
        }
      }
    } finally {
      await done();
    }
  },
);
