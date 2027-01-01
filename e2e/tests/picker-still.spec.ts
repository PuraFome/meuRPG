import { expect, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { beginAttackCombatRPC, tableForCombat } from './combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { newSignedInContext, openActionTab } from './support';
import { beamCasterTable } from './zones-support';

// On a phone a tap never moves the map under the finger: each square of it is at the same place of the screen, and has the
// same size, before the tap, right after it and once the server answered. One test for each picker: the first place of an
// area, the move of an area that stays, and a teleport.

const PHONE = { width: 390, height: 844 };

type Box = { x: number; y: number; width: number; height: number };
const boxOf = (square: Locator): Promise<Box> =>
  square.evaluate((el) => {
    const { x, y, width, height } = el.getBoundingClientRect();
    return { x, y, width, height };
  });

/** The box of a square once it has been at one place for ten frames: the sheet is open and the map centred. */
function stillBox(square: Locator): Promise<Box> {
  return square.evaluate(
    (el) =>
      new Promise<Box>((resolve) => {
        let last = '';
        let still = 0;
        const frame = () => {
          const { x, y, width, height } = el.getBoundingClientRect();
          const now = JSON.stringify({ x, y, width, height });
          still = now === last ? still + 1 : 0;
          last = now;
          if (still < 10) {
            requestAnimationFrame(frame);
          } else {
            resolve(JSON.parse(now) as Box);
          }
        };
        requestAnimationFrame(frame);
      }),
  );
}

/** A tap some squares over from a token: the token's own square stays where it was, until `said` is read and after it. */
async function tapStaysStill(p: Page, token: Locator, over: { cols: number; rows: number }, said: Locator): Promise<void> {
  const before = await stillBox(token);
  const at = { x: before.x + before.width / 2 + over.cols * 44, y: before.y + before.height / 2 + over.rows * 44 };
  await p.touchscreen.tap(at.x, at.y);
  expect(await boxOf(token), 'right after the tap').toEqual(before);
  await expect(said).toBeVisible();
  expect(await stillBox(token), 'once it is answered').toEqual(before);
}

async function phoneTable(browser: Parameters<typeof newSignedInContext>[0], name: string) {
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
  const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: PHONE, hasTouch: true });
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, true, true);
  await beginAttackCombatRPC(
    m,
    table,
    { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 },
    { 'Capitão Goblin': [6, 7], 'Goblin 1': [9, 9], 'Goblin 2': [14, 10] },
  );
  await openSessionPage(p, table.campaignId);
  await openActionTab(p, 'Magias');
  return {
    p,
    done: async () => {
      await endOpenSessionRPC(m, table.campaignId);
      await master.close();
      await player.close();
    },
  };
}

test('no celular, pôr o ponto de uma área não move o mapa', { tag: ['@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { p, done } = await phoneTable(browser, 'Ponto parado');
  try {
    await p.getByRole('button', { name: 'Conjurar Sono' }).click();
    const sheet = p.getByRole('dialog', { name: 'Conjurar Sono' });
    const token = sheet.locator('app-area-window [data-id]').first();
    await tapStaysStill(p, token, { cols: 1, rows: 1 }, sheet.getByText(/criaturas? na área/).first());
    // another square: the words change, the map does not
    await tapStaysStill(p, token, { cols: -2, rows: 1 }, sheet.getByText(/na área/).first());
  } finally {
    await done();
  }
});

test('no celular, escolher para onde vai uma área que fica no mapa não move o mapa', { tag: ['@RN-37'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await beamCasterTable(browser, 'Área parada', { width: PHONE.width, hasTouch: true });
  try {
    await t.p.getByRole('button', { name: 'Mover o Raio Lunar' }).click();
    const sheet = t.p.getByRole('dialog', { name: 'Mover o Raio Lunar' });
    // the square where the area stands, in the middle of the window
    const now = sheet.locator('app-area-window .zm__now .ao__diamond');
    await tapStaysStill(t.p, now, { cols: 2, rows: 1 }, sheet.getByText(/na área/).first());
    await tapStaysStill(t.p, now, { cols: -2, rows: 1 }, sheet.getByText(/na área/).first());
  } finally {
    await t.done();
  }
});

test('no celular, escolher o espaço de um teleporte não move o mapa', { tag: ['@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { p, done } = await phoneTable(browser, 'Teleporte parado');
  try {
    await p.getByRole('button', { name: /^Conjurar Passo Nebuloso/ }).click();
    const sheet = p.getByRole('dialog', { name: /Passo Nebuloso/ });
    const captain = sheet.locator('app-area-window [data-id]').filter({ hasText: 'C' }).first();
    await captain.scrollIntoViewIfNeeded();
    await tapStaysStill(p, captain, { cols: 0, rows: 1 }, sheet.getByText(/^Espaço a .* de você\.$/));
    // the captain's own square is taken: the refusal stands over the buttons
    await tapStaysStill(p, captain, { cols: 0, rows: 0 }, sheet.getByText(/Esse espaço não está disponível/).first());
  } finally {
    await done();
  }
});
