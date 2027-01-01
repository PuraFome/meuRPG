import { expect } from '@playwright/test';

import { test } from './diagnostics';
import { expectFirst, expectHeld, expectTurnInRoom, list, longFight, nextTurn, turnItem, type LongFight } from './turn-row-support';

// The row of the turn (#1906): the list follows the turn by its own scroll, and the turn's row, scrolled away, stays at the
// edge it would leave by. A laptop's list scrolls in its column; a phone's page scrolls, and nothing moves it but the hand.

const laptop = { width: 1366, height: 850 };
const phone = { width: 390, height: 844 };

const scrollY = (t: LongFight) => t.m.evaluate(() => window.scrollY);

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
    await t.passTo('Goblin 13');
    // The list has followed before the hand takes it.
    await expectFirst(t.m, 'Goblin 12');
    await listTo(t, 0);
    await expectHeld(t.m, 'bottom');
    await expect(turnItem(t.m).getByText('Goblin 13', { exact: true })).toBeInViewport({ ratio: 1 });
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
