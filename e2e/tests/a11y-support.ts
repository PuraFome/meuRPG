import AxeBuilder from '@axe-core/playwright';
import { expect, type Locator, type Page } from '@playwright/test';
import { expectAligned } from './layout';
import { expectLoaded } from './loaded';

// What the a11y-<area>.spec.ts files share. Those files check, as
// docs/design/README.md#how-a-screen-is-made says, that every screen passes axe
// with no serious or critical violation of WCAG 2.1 A and AA, in the light and
// the dark theme (contrast is checked per theme), at desktop and phone widths.
//
// Each test builds its own campaign and NPC through the API, so the screens
// have real content, and reuses the saved sign-in (no /auth/login hit).

export const wcag = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

/** Scans the page and fails with one readable line per serious or critical
 * violation (the rule, what it means and the first few elements), then runs
 * the layout checks of layout.ts on the same screen: icons in line with
 * their words, nothing over an icon, tiles centred. */
export async function expectScreenPasses(page: Page, screen: string): Promise<void> {
  // A dialog fading in, or a button whose focus ring is still fading, has
  // colours between two states: axe would judge the contrast of a frame nobody
  // stops on. Wait until every animation that ends has ended ("pending" ones,
  // a dialog's first frame, included; a looping one never ends), checked two
  // frames later, so that focus the app moves after rendering, and the
  // transition it starts, are seen too.
  await page.waitForFunction(
    () =>
      new Promise<boolean>((resolve) => {
        requestAnimationFrame(() =>
          requestAnimationFrame(() =>
            resolve(
              document
                .getAnimations()
                .every(
                  (a) =>
                    a.playState === 'finished' || a.playState === 'idle' || a.effect?.getComputedTiming().iterations === Infinity,
                ),
            ),
          ),
        );
      }),
    undefined,
    { timeout: 5_000 },
  );
  const results = await new AxeBuilder({ page }).withTags(wcag).analyze();
  const serious = results.violations
    .filter((v) => v.impact === 'serious' || v.impact === 'critical')
    .map(
      (v) =>
        `${screen}: ${v.id} (${v.impact}) ${v.help}: ${v.nodes
          .slice(0, 3)
          .map((n) => `${n.target.join(' ')} ${n.html.slice(0, 160)} ${JSON.stringify([...n.any, ...n.all, ...n.none].map((c) => c.data))}`)
          .join(' | ')}`,
    );
  expect(serious).toEqual([]);
  await expectAligned(page, screen);
}

/** Opens a route and waits for its h1 and for its sections' calls to
 * finish, so axe scans the loaded screen. (A loading state must pass too:
 * a spinner needs an accessible name. This just keeps each scan about one
 * state.) */
export async function open(page: Page, route: string): Promise<void> {
  await page.goto(route);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expectLoaded(page);
}

// The viewport of a scan at a width: phone, tablet or desktop height.
export const sizeOf = (width: number) => ({ width, height: width >= 768 ? 900 : width <= 320 ? 568 : 844 });

/** The concentration line's button sits right under its words (#1627): no empty room between them on a phone. */
export async function expectWordsByButton(line: Locator): Promise<void> {
  const words = (await line.locator('.conc__text').boundingBox())!;
  const button = (await line.getByRole('button').boundingBox())!;
  expect(button.y - (words.y + words.height)).toBeLessThan(24);
}
