import { expect } from '@playwright/test';

import { attackFirstTable, rollUntilHit } from './attack-first-support';
import { test } from './diagnostics';

// The master attacks without a scroll (#1906): "Rolar ataque" of the creature on turn is on the screen as the page opens,
// and the second tap of a double click neither rolls nor applies the damage that took its place.

for (const viewport of [
  { width: 1366, height: 850 },
  { width: 390, height: 844 },
]) {
  test(`o "Rolar ataque" da vez está na tela com a página no topo, em ${viewport.width} × ${viewport.height}`, { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await attackFirstTable(browser, `Atacar sem rolar ${viewport.width}`, viewport);
    try {
      const roll = t.card.getByRole('button', { name: 'Rolar ataque' });
      expect(await t.m.evaluate(() => scrollY)).toBe(0);
      await expect(roll).toBeInViewport({ ratio: 1 });
      // Nothing fixed (the phone's turn bar) stands over it.
      expect(
        await roll.evaluate((button) => {
          const box = button.getBoundingClientRect();
          return button.contains(document.elementFromPoint(box.x + box.width / 2, box.bottom - 2));
        }),
      ).toBe(true);
    } finally {
      await t.done();
    }
  });
}

test('o segundo toque de um toque duplo no "Rolar ataque" que acerta não aplica o dano', { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await attackFirstTable(browser, 'Toque duplo no ataque', { width: 1366, height: 850 });
  const { m, card } = t;
  try {
    let sent = 0;
    m.on('request', (r) => {
      if (/\/(RollDamage|ApplyDamage)$/.test(r.url())) sent += 1;
    });
    const damage = card.getByRole('button', { name: 'Rolar dano' });
    const missed = card.locator('app-npc-result .last');
    await rollUntilHit(t);
    // The second tap of the gesture that rolled the attack (`detail` 2) falls on what took the button's place.
    await damage.dispatchEvent('click', { detail: 2 });
    await expect(damage).toBeEnabled();
    expect(sent).toBe(0);
    await damage.click();
    const apply = card.getByRole('button', { name: /^Aplicar \d+ de dano$/ });
    await expect(apply).toBeVisible();
    await apply.dispatchEvent('click', { detail: 2 });
    await expect(apply).toBeEnabled();
    expect(sent).toBe(1);
    await apply.click();
    await expect(missed).toContainText(/acertou|crítico/);
    await expect(missed).toContainText(/Dano de \d+ aplicado\./);
    await expect(card.getByRole('button', { name: 'Rolar ataque' })).toBeVisible();
    expect(sent).toBe(2);
  } finally {
    await t.done();
  }
});
