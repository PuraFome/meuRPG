import { expect, type Browser, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { beginAttackCombatRPC, getEncounterRPC, pensantusCasting, tableForCombat } from './combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { undoFire } from './ready-map-support';
import { waitForEncounterRevision } from './revision-support';
import { callRPC, newSignedInContext } from './support';

// The automatic pass of a player's reaction (RN-31) counts on the server's clock: the age the server sends with the window, so a
// reload, a page that reads the fight again and an undo all count right. Only the page's time can be jumped; the server's 10 s
// mark is waited for by reading the fight until it says `unanswered`.

const captainFirst = { 'Capitão Goblin': 20, Pensantus: 15, 'Goblin 1': 5, 'Goblin 2': 4 };
const captainAdjacent: Record<string, [number, number]> = { 'Capitão Goblin': [6, 7], 'Goblin 1': [9, 9], 'Goblin 2': [14, 10] };
const phone = { width: 390, height: 844 };
const shieldName = 'Você foi atingido: usar Escudo Arcano?';

interface ShieldTable {
  m: Page;
  p: Page;
  campaignId: string;
  done: () => Promise<void>;
}

/** The Capitão hits Pensantus with the scimitar: his Escudo asks him. Both screens are phones; the master's clock can be jumped. */
async function shieldTable(browser: Browser, name: string): Promise<ShieldTable> {
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: phone });
  await master.clock.install();
  const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: phone });
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, true, true, { sheet: pensantusCasting });
  const begun = await beginAttackCombatRPC(m, table, captainFirst, captainAdjacent);
  const { campaignId } = table;
  await openSessionPage(m, campaignId);
  await openSessionPage(p, campaignId);
  const id = (label: string) => begun.combatants.find((c) => c.label === label)!.id;
  const hit = await callRPC(m, 'meurpg.play.v1.CombatService/RollAttack', {
    campaignId,
    encounterId: begun.id,
    attackerId: id('Capitão Goblin'),
    attackKey: 'equipment:scimitar',
    targetId: id('Pensantus'),
    d20Face: 11,
    idempotencyKey: crypto.randomUUID(),
  });
  expect(hit.ok(), await hit.text()).toBeTruthy();
  await waitForEncounterRevision([m, p], await getEncounterRPC(m, campaignId));
  return {
    m,
    p,
    campaignId,
    done: async () => {
      await endOpenSessionRPC(m, campaignId);
      await master.close();
      await player.close();
    },
  };
}

/** The open reaction windows the master reads. */
async function openWindows(m: Page, campaignId: string): Promise<{ unanswered?: boolean; status?: string }[]> {
  const enc = (await getEncounterRPC(m, campaignId)) as unknown as { reactionWindows?: { unanswered?: boolean; status?: string }[] };
  return (enc.reactionWindows ?? []).filter((w) => w.status === 'REACTION_WINDOW_STATUS_OPEN');
}

/** Waits for the server's 10 s mark on the open window. */
async function cameToTheMaster(m: Page, campaignId: string): Promise<void> {
  await expect.poll(async () => (await openWindows(m, campaignId))[0]?.unanswered ?? false).toBe(true);
}

test('a barra do mestre no celular conta, passa depois da marca dos 10 s e passa de novo depois do desfazer', { tag: ['@RN-31', '@MR-053'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, campaignId, done } = await shieldTable(browser, 'Relógio da reação');
  try {
    const bar = m.locator('.phone__bar');
    await expect(bar).toContainText(/Esperando a reação de Pensantus.*passa sozinho em \d+ s/);

    // Past the mark the question is the master's too, and the count goes on: a reload reads the age the server has.
    await cameToTheMaster(m, campaignId);
    await m.reload();
    await expect(m.getByTestId('reaction-unanswered')).toBeVisible();
    await expect(bar).toContainText(/Falta responder por Pensantus.*passa sozinho em (1?\d|20) s/);

    await m.clock.fastForward(31_000);
    await expect.poll(async () => (await openWindows(m, campaignId)).length).toBe(0);
    await expect(m.getByTestId('reaction-unanswered')).toHaveCount(0);

    // The undo asks again: a new wait, and a pass of its own.
    await undoFire(m, campaignId);
    await expect(bar).toContainText(/Esperando a reação de Pensantus.*passa sozinho em \d+ s/);
    await m.clock.fastForward(31_000);
    await expect.poll(async () => (await openWindows(m, campaignId)).length).toBe(0);
  } finally {
    await done();
  }
});

test('o aviso do jogador continua a contagem depois de recarregar', { tag: ['@RN-31'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, p, campaignId, done } = await shieldTable(browser, 'Relógio recarregado');
  try {
    const prompt = p.getByRole('alertdialog', { name: shieldName });
    await expect(prompt).toContainText(/Se você não responder, passa sozinho em \d+ s\./);
    await cameToTheMaster(m, campaignId);
    await p.reload();
    await expect(prompt).toContainText(/Se você não responder, passa sozinho em (1?\d|20) s\./);
  } finally {
    await done();
  }
});
