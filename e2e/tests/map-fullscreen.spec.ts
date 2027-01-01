import { expect, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { grog, rollsTable } from './combat-rolls-support';
import { openSessionPage } from './live-session-support';

// The master's "Ver mapa" (docs/design/combat.md, "The map's card"): the fight's own page in full screen, without the app's
// bar and the session's header. It follows the browser; where the browser has no full screen for a page, the page covers the
// window by itself.

// Goblin 1 goes first, so the head of a phone's full screen says its turn.
const faces = { 'Goblin 1': 20, Grog: 5, 'Capitão Goblin': 4, 'Goblin 2': 3 };

const fullElement = (page: Page) => page.evaluate(() => document.fullscreenElement?.tagName.toLowerCase() ?? '');

/** Whether the element in full screen holds the first element matching `selector`. */
const fullHolds = (page: Page, selector: string) =>
  page.evaluate((s) => !!document.fullscreenElement?.contains(document.querySelector(s)), selector);

const inertCount = (page: Page) => page.evaluate(() => document.querySelectorAll('[inert]').length);

test('o mestre vê a luta inteira em tela cheia com "Ver mapa" e volta à mesma página', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const { m, campaignId, done } = await rollsTable(browser, 'Tela cheia', grog, {}, faces);
  try {
    await m.setViewportSize({ width: 1280, height: 640 });
    await openSessionPage(m, campaignId);
    const fold = m.getByRole('button', { name: 'Recolher a ordem de iniciativa' });
    const see = m.getByRole('button', { name: 'Ver mapa' });
    await expect(fold).toBeVisible();
    await m.evaluate(() => window.scrollTo(0, 80));
    await see.scrollIntoViewIfNeeded();
    const scroll = await m.evaluate(() => window.scrollY);
    expect(scroll).toBeGreaterThan(0);

    await see.click();
    await expect.poll(() => fullElement(m)).toBe('app-combat-view');
    const exit = m.getByRole('button', { name: 'Sair da tela cheia' });
    await expect(exit).toHaveAttribute('aria-pressed', 'true');
    // The order is folded, the column of the turn and the bar are there, and the app's bar and the session's header are not.
    await expect(m.getByRole('button', { name: 'Abrir a ordem de iniciativa' })).toBeVisible();
    await expect(m.locator('app-session-rail')).toBeVisible();
    expect(await fullHolds(m, 'app-session-rail')).toBe(true);
    await expect(m.locator('app-combat-bar')).toBeInViewport();
    expect(await fullHolds(m, 'app-combat-bar')).toBe(true);
    expect(await fullHolds(m, 'header.app-bar')).toBe(false);
    expect(await fullHolds(m, 'app-session-header')).toBe(false);

    await exit.click();
    await expect.poll(() => fullElement(m)).toBe('');
    await expect(see).toHaveAttribute('aria-pressed', 'false');
    await expect(fold).toBeVisible();
    await expect.poll(() => m.evaluate(() => window.scrollY)).toBe(scroll);
  } finally {
    await done();
  }
});

test('no celular, "Ver mapa" mostra o mapa e o "Turno" juntos, e "Fechar o mapa" devolve o foco', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const { m, campaignId, done } = await rollsTable(browser, 'Tela cheia no celular', grog, {}, faces, { masterWidth: 390 });
  try {
    await openSessionPage(m, campaignId);
    await m.getByRole('tab', { name: /^Mapa/ }).click();
    const see = m.getByRole('button', { name: 'Ver mapa' });
    await see.click();
    await expect.poll(() => fullElement(m)).toBe('app-combat-view');
    await expect(m.locator('.phone__head')).toContainText('Vez do Goblin 1');
    await expect(m.locator('#ptab-panel-map')).toBeInViewport();
    await expect(m.locator('#ptab-panel-turn')).toBeInViewport();
    const close = m.getByRole('button', { name: 'Fechar o mapa' });
    await expect(close).toBeFocused();

    await close.click();
    await expect.poll(() => fullElement(m)).toBe('');
    await expect(see).toBeFocused();
  } finally {
    await done();
  }
});

test('onde o navegador não tem tela cheia, "Ver mapa" cobre a janela sozinho e não deixa nada inerte ao sair', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const { m, campaignId, done } = await rollsTable(browser, 'Tela cheia sem a do navegador', grog, {}, faces, { masterWidth: 390 });
  try {
    // An iPhone's browser has no full screen for a page.
    await m.addInitScript(() => Object.defineProperty(Document.prototype, 'fullscreenEnabled', { configurable: true, get: () => false }));
    await openSessionPage(m, campaignId);
    await m.getByRole('tab', { name: /^Mapa/ }).click();
    const see = m.getByRole('button', { name: 'Ver mapa' });
    await expect(see).toBeVisible();
    const inert = await inertCount(m);

    await see.click();
    const close = m.getByRole('button', { name: 'Fechar o mapa' });
    await expect(close).toBeFocused();
    expect(await fullElement(m)).toBe('');
    const view = m.locator('app-combat-view');
    await expect.poll(() => view.boundingBox()).toEqual({ x: 0, y: 0, ...m.viewportSize()! });
    await expect.poll(() => m.evaluate(() => !!document.querySelector('header.app-bar')?.closest('[inert]'))).toBe(true);

    await close.click();
    await expect(close).toHaveCount(0);
    await expect.poll(() => inertCount(m)).toBe(inert);
    await expect(see).toBeVisible();
  } finally {
    await done();
  }
});
