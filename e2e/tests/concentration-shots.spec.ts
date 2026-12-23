import { mkdirSync } from 'node:fs';
import { join } from 'node:path';

import { concentrationInCombat, concentrationOutside, trapResistanceOutside, type Scheme, type Visit } from './concentration-support';
import { test } from './diagnostics';

// The screenshots of #1627 and #1166 (a screenshot driver, not a test of the app), at 390, 768 and 1280 px in both themes, at 2x:
// `<issue>-<state>-depois-<width>-<claro|escuro>.png` in the folder `E2E_SHOTS_DIR` names. Without it nothing is registered.
// #1627 shoots the page; #1166 only its card.

const dir = process.env.E2E_SHOTS_DIR ?? '';

const fileOf = (issue: number, shot: string, scheme: Scheme, width: number): string => {
  mkdirSync(dir, { recursive: true });
  return join(dir, `${issue}-${shot}-depois-${width}-${scheme === 'light' ? 'claro' : 'escuro'}.png`);
};

const shootAt =
  (scheme: Scheme, width: number): Visit =>
  async (page, _what, shot) => {
    await page.locator('app-concentration-line').last().scrollIntoViewIfNeeded();
    await page.screenshot({ path: fileOf(1627, shot, scheme, width), animations: 'disabled' });
  };

const shootTrapCard =
  (scheme: Scheme, width: number): Visit =>
  async (page, _what, shot) => {
    const card = page.locator('app-trap-damages section');
    // In the middle of the screen, clear of the phone's bar at the bottom.
    await card.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await card.screenshot({ path: fileOf(1166, shot, scheme, width), animations: 'disabled' });
  };

for (const scheme of dir ? (['light', 'dark'] as const) : []) {
  for (const width of [390, 768, 1280]) {
    test(`capturas da concentração no combate, ${width} px, ${scheme}`, async ({ browser }) => {
      await concentrationInCombat(browser, scheme, width, shootAt(scheme, width), 2);
    });
    test(`capturas da concentração fora do combate, ${width} px, ${scheme}`, async ({ browser }) => {
      await concentrationOutside(browser, scheme, width, shootAt(scheme, width), 2);
    });
    test(`capturas do dano de armadilha com resistência, ${width} px, ${scheme}`, async ({ browser }) => {
      await trapResistanceOutside(browser, scheme, width, shootTrapCard(scheme, width), 2);
    });
  }
}
