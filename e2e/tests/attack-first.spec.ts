import { expect, type Locator } from '@playwright/test';

import { attackFirstTable, rollUntilHit } from './attack-first-support';
import { test } from './diagnostics';

// The master attacks without a scroll (#1906): "Rolar ataque" of the creature on turn is on the screen as the page opens,
// what his roll gave is brought into view, and the second tap of a double click neither rolls nor applies the damage that took its place.

/** Nothing stands over the foot of the element: not the session's bars, not the turn's. */
const uncovered = (target: Locator) =>
  target.evaluate((element) => {
    const box = element.getBoundingClientRect();
    return [box.top + 2, box.bottom - 2].every((y) => element.contains(document.elementFromPoint(box.x + box.width / 2, y)));
  });

test('o "Rolar ataque" da vez está na tela com a página no topo, em 1366 × 850', { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await attackFirstTable(browser, 'Atacar sem rolar 1366', { width: 1366, height: 850 });
  try {
    const roll = t.card.getByRole('button', { name: 'Rolar ataque' });
    expect(await t.m.evaluate(() => scrollY)).toBe(0);
    await expect(roll).toBeInViewport({ ratio: 1 });
    expect(await uncovered(roll)).toBe(true);
  } finally {
    await t.done();
  }
});

test('o resultado digitado no fim do formulário aparece na tela, com o "Rolar dano", em 1280 × 850', { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await attackFirstTable(browser, 'Resultado à vista', { width: 1280, height: 850 });
  const { card } = t;
  try {
    await card.getByRole('button', { name: 'Digitar o resultado' }).click();
    await card.getByLabel(/Role 1d20/).fill('19');
    await card.getByRole('button', { name: 'Confirmar 19' }).click();
    const head = card.locator('app-npc-result .res__head');
    const damage = card.getByRole('button', { name: 'Rolar dano' });
    for (const seen of [head, damage]) {
      await expect(seen).toBeInViewport({ ratio: 1 });
      expect(await uncovered(seen)).toBe(true);
    }
    await damage.click();
    await card.getByRole('button', { name: /^Aplicar \d+ de dano$/ }).click();
    const line = card.locator('app-npc-result .last');
    await expect(line).toContainText(/Dano de \d+ aplicado\./);
    await expect(line).toBeInViewport({ ratio: 1 });
    expect(await uncovered(line)).toBe(true);
  } finally {
    await t.done();
  }
});

test('o segundo toque de um toque duplo no "Rolar ataque" que acerta não aplica o dano', { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await attackFirstTable(browser, 'Toque duplo no ataque', { width: 1366, height: 850 });
  const { m, card } = t;
  try {
    let sent = 0;
    m.on('request', (r) => {
      if (/\/(RollDamage|ApplyPendingDamage)$/.test(r.url())) sent += 1;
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
