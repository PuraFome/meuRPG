import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

import { concentrationInCombat, concentrationOutside, type Scheme, type Visit } from './concentration-support';
import { test } from './diagnostics';

// The screenshots of #1627 (a screenshot driver, not a test of the app), at 390, 768 and 1280 px in both themes, at 2x:
// `1627-<state>-depois-<width>-<claro|escuro>.png` in the folder `E2E_SHOTS_DIR` names. Without it nothing is registered.

const dir = process.env.E2E_SHOTS_DIR ?? '';

const shootAt = (scheme: Scheme, width: number): Visit => {
  mkdirSync(dir, { recursive: true });
  return async (page, _what, shot) => {
    await page.locator('app-concentration-line').last().scrollIntoViewIfNeeded();
    const theme = scheme === 'light' ? 'claro' : 'escuro';
    await page.screenshot({ path: join(dir, `1627-${shot}-depois-${width}-${theme}.png`), animations: 'disabled' });
  };
};

for (const scheme of dir ? (['light', 'dark'] as const) : []) {
  for (const width of [390, 768, 1280]) {
    test(`capturas da concentração no combate, ${width} px, ${scheme}`, async ({ browser }) => {
      await concentrationInCombat(browser, scheme, width, shootAt(scheme, width), 2);
    });
    test(`capturas da concentração fora do combate, ${width} px, ${scheme}`, async ({ browser }) => {
      await concentrationOutside(browser, scheme, width, shootAt(scheme, width), 2);
    });
  }
}
