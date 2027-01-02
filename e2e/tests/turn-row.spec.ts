import { expect, type Page } from '@playwright/test';

import { summonCannon } from './cannon-support';
import { openOrderRow } from './combat-layout';
import { beginCreatureCombat, passTurnsTo, sessionRoute, tableForCreatureCombat } from './creatures-combat-support';
import { test } from './diagnostics';
import { endOpenSessionRPC } from './live-session-support';
import { authStatePath } from './support';
import { expectFirst, expectHeld, expectTurnInRoom, list, longFight, nextTurn, turnItem, type LongFight } from './turn-row-support';

// The row of the turn (#1906): the list follows the turn by its own scroll, and the turn's row, scrolled away, stays at the
// edge it would leave by. A laptop's list scrolls in its column; a phone's page scrolls, and nothing moves it but the hand.

const laptop = { width: 1366, height: 850 };
const phone = { width: 390, height: 844 };

const scrollY = (t: LongFight) => t.m.evaluate(() => window.scrollY);

/** Takes the focus and the pointer out of the list, which follows no turn while it is in use. */
async function letGo(m: Page): Promise<void> {
  await m.evaluate(() => (document.activeElement as HTMLElement).blur());
  await m.mouse.move(0, 0);
}

/** Scrolls the list to one of its ends, as a hand would. */
const listTo = (t: LongFight, top: number) => list(t.m).evaluate((element, to) => (element.scrollTop = to), top);
const pageTo = (t: LongFight, top: number) => t.m.evaluate((to) => window.scrollTo(0, to), top);

test('a lista segue a vez com uma linha acima, sem mover a página, em 1366 × 850', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await longFight(browser, 'A linha da vez', laptop);
  try {
    await t.passTo('Goblin 3');
    const before = await scrollY(t);
    await nextTurn(t.m);
    await expect(turnItem(t.m)).toContainText('Goblin 4');
    await expectTurnInRoom(t.m);
    await expectFirst(t.m, 'Goblin 3');
    expect(await scrollY(t)).toBe(before);

    await listTo(t, 10_000);
    await expectHeld(t.m, 'top');
    await expect(turnItem(t.m).getByText('Goblin 4', { exact: true })).toBeInViewport({ ratio: 1 });
    // A press on the held row takes the reader to its place, where it opens; a second one closes it.
    const head = turnItem(t.m).locator('.row__head');
    await head.click();
    await expect(head).toHaveAttribute('aria-expanded', 'true');
    await expect(turnItem(t.m)).not.toHaveClass(/mo-held/);
    await expectTurnInRoom(t.m);
    await head.click();
    await expect(head).toHaveAttribute('aria-expanded', 'false');
    await letGo(t.m);
    await t.passTo('Goblin 10');
    // The list has followed before the hand takes it.
    await expectFirst(t.m, 'Goblin 9');
    await listTo(t, 0);
    await expectHeld(t.m, 'bottom');
    await expect(turnItem(t.m).getByText('Goblin 10', { exact: true })).toBeInViewport({ ratio: 1 });
    await expect(t.m.getByRole('button', { name: /^Mais \d+ abaixo$/ })).toBeVisible();
    expect(await scrollY(t)).toBe(before);
  } finally {
    await t.done();
  }
});

test('a linha da vez e o "Rolar ataque" estão na tela com a página no topo, em 1366 × 850', { tag: ['@MR-012', '@MR-013'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await longFight(browser, 'Vez e ataque', laptop);
  try {
    await t.passTo('Goblin 4');
    const card = t.m.getByRole('region', { name: /^(Ações do|Vez do) Goblin 4$/ });
    await expectTurnInRoom(t.m);
    await expect(turnItem(t.m)).toBeInViewport({ ratio: 1 });
    await expect(card.getByRole('button', { name: 'Rolar ataque' })).toBeInViewport({ ratio: 1 });
    expect(await scrollY(t)).toBe(0);
  } finally {
    await t.done();
  }
});

test('o turno conjunto segue a vez e fica preso na primeira linha da caixa, em 1366 × 850', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await longFight(browser, 'Turno conjunto preso', laptop);
  try {
    await t.passTo('Goblin 6');
    await nextTurn(t.m);
    await expect(turnItem(t.m)).toContainText('Turno conjunto');
    await expectTurnInRoom(t.m);
    await expectFirst(t.m, 'Goblin 6');
    expect(await scrollY(t)).toBe(0);

    for (const [to, edge] of [[10_000, 'top'], [0, 'bottom']] as const) {
      await listTo(t, to);
      await expectHeld(t.m, edge);
      await expect(turnItem(t.m).getByText('Turno conjunto')).toBeInViewport({ ratio: 1 });
      await expect(turnItem(t.m).getByText('Goblin 8', { exact: true })).toBeHidden();
    }
  } finally {
    await t.done();
  }
});

test('no celular a vez fica à vista entre as barras, e a página não se move quando o turno passa', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await longFight(browser, 'A linha da vez no celular', phone);
  try {
    await t.passTo('Goblin 10');
    await t.m.getByRole('tab', { name: /^Ordem/ }).click();
    const before = await scrollY(t);
    await nextTurn(t.m);
    await expect(turnItem(t.m)).toContainText('Goblin 11');
    await expectTurnInRoom(t.m);
    expect(await scrollY(t)).toBe(before);

    await pageTo(t, 0);
    await expectHeld(t.m, 'bottom');
    await expect(turnItem(t.m).getByText('Goblin 11', { exact: true })).toBeInViewport({ ratio: 1 });
    await t.passTo('Goblin 2');
    await pageTo(t, 100_000);
    await expectHeld(t.m, 'top');
    await expect(turnItem(t.m).getByText('Goblin 2', { exact: true })).toBeInViewport({ ratio: 1 });
  } finally {
    await t.done();
  }
});

test('a linha da vez presa fecha a parte aberta e a criatura comandada, em 1366 × 650', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste', 'E-mail Não Verificado'] as const).map((user) =>
      browser.newContext({ storageState: authStatePath(user), viewport: { width: 1366, height: 650 } }),
    ),
  );
  const [m, p, t] = await Promise.all(contexts.map((c) => c.newPage()));
  await Promise.all([m.goto('/'), p.goto('/'), t.goto('/')]);
  const table = await tableForCreatureCombat(m, p, t, `A linha da vez com o canhão ${Date.now()}`);
  const { campaignId } = table;
  try {
    await summonCannon(m, p, campaignId, table.heroId);
    await beginCreatureCombat(m, table, { Sálvia: p, Toren: t }, { Sálvia: 20, Toren: 12, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 3 }, {
      'Canhão': [6, 8],
      'Capitão Goblin': [21, 3],
      'Goblin 1': [18, 5],
      'Goblin 2': [20, 7],
    });
    await passTurnsTo(m, campaignId, 'Sálvia');
    await m.goto(sessionRoute(campaignId));
    // The other rows open too, so the list is long enough to scroll the turn's item out of it.
    for (const label of ['Sálvia', 'Canhão', 'Toren', 'Capitão Goblin']) {
      await openOrderRow(m, label);
    }
    await letGo(m);
    // Opening the last rows took the turn's item out of the list's room.
    await list(m).evaluate((element) => (element.scrollTop = 0));
    const opened = turnItem(m).locator('.row__open').filter({ visible: true });
    const commanded = turnItem(m).locator('.row--under');
    await expect(opened).toHaveCount(2);
    await expect(commanded).toBeVisible();

    await list(m).evaluate((element) => (element.scrollTop = 10_000));
    await expectHeld(m, 'top');
    await expect(opened).toHaveCount(0);
    await expect(commanded).toBeHidden();
    await expect(turnItem(m).locator('.row__head').first()).toHaveAttribute('aria-expanded', 'false');
  } finally {
    await endOpenSessionRPC(m, campaignId);
    await Promise.all(contexts.map((c) => c.close()));
  }
});

/**
 * What is wrong with the order inside the rail, or ''. A held row stands at the edge of what is seen of the rail, or goes
 * out with its own list; with none held, every row is in its place, one under the other.
 */
const faultInRail = (m: Page) =>
  m.evaluate(() => {
    const rail = document.querySelector('.tri__rail .rail__panels')!.getBoundingClientRect();
    const order = document.querySelector('.tri__rail app-order-list .order__scroll')!.getBoundingClientRect();
    const held = document.querySelector('.tri__rail app-order-list .mo-held');
    if (held) {
      const box = held.getBoundingClientRect();
      const atTop = held.classList.contains('mo-held--top');
      const edge = atTop ? rail.top : Math.min(rail.bottom, window.innerHeight);
      const off = atTop ? box.top - edge : box.bottom - edge;
      const gone = atTop ? box.top < edge && order.bottom - box.bottom <= 16 : box.bottom > edge && box.top - order.top <= 16;
      return Math.abs(off) <= 1 || gone ? '' : `held ${Math.round(off)}px off the edge`;
    }
    const rows = [...document.querySelectorAll('.tri__rail app-order-list li.row')].map((row) => row.getBoundingClientRect());
    const apart = rows.slice(1).map((row, i) => row.top - rows[i].bottom);
    return apart.every((gap) => gap >= -1 && gap <= 8) ? '' : `rows ${apart.map(Math.round).join()}px apart`;
  });

test('na coluna da direita a linha da vez presa fica na borda do que se vê, em 1100 × 800', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  // Eight in the fight, and Goblin 4 is the sixth.
  const t = await longFight(browser, 'A vez na coluna', { width: 1100, height: 800 }, 'light', 6);
  try {
    await t.passTo('Goblin 4');
    await expect(turnItem(t.m)).toContainText('Goblin 4');
    await letGo(t.m);
    const rail = t.m.locator('.tri__rail .rail__panels');
    const end = await rail.evaluate((element) => element.scrollHeight - element.clientHeight);
    expect(end).toBeGreaterThan(0);
    const down = Array.from({ length: Math.ceil(end / 60) + 1 }, (_, i) => Math.min(i * 60, end));
    const seen = new Set<boolean>();
    for (const to of [...down, ...[...down].reverse()]) {
      await rail.evaluate((element, top) => (element.scrollTop = top), to);
      await expect.poll(() => faultInRail(t.m), { message: `the rail at ${to}px` }).toBe('');
      seen.add((await t.m.locator('.tri__rail app-order-list .mo-held').count()) > 0);
    }
    // The row was held at some stop: the walk went past it.
    expect(seen.has(true)).toBe(true);
    // Where the browser does not anchor the scroll (Safari), a card that grows over the order pushes the row out with no
    // scroll: it is held at once.
    const held = t.m.locator('.tri__rail app-order-list .mo-held');
    await rail.evaluate((element) => {
      const order = element.querySelector('app-order-list .order__scroll')!.getBoundingClientRect();
      element.style.overflowAnchor = 'none';
      element.scrollTop += order.bottom - Math.min(element.getBoundingClientRect().bottom, window.innerHeight);
    });
    await expect(held).toHaveCount(0);
    await t.m.locator('.tri__rail app-combat-order-block').evaluate((order) => {
      const card = document.createElement('div');
      card.style.minHeight = '400px';
      order.before(card);
    });
    await expect(held).toHaveCount(1);
    expect(await faultInRail(t.m)).toBe('');
  } finally {
    await t.done();
  }
});
