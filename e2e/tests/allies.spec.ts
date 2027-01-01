import { expect, type Browser, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { type Combatant, type Encounter, combatRPC, getEncounterRPC, startEncounterRPC, tableForCombat } from './combat-support';
import { clickStartCombat, endOpenSessionRPC, openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { newSignedInContext } from './support';

// An ally from the start (#1683) and a band of hidden creatures shown in one change (#1905).

type Sided = Combatant & { side?: string };
const named = (enc: Encounter, label: string) => enc.combatants.find((c) => c.label === label) as Sided;
const order = (page: Page) => page.getByRole('region', { name: 'Ordem', exact: true }).getByRole('list');
/** Squares between two combatants, a diagonal counting one. */
const apart = (a: Combatant, b: Combatant) => Math.max(Math.abs((a.col ?? 0) - (b.col ?? 0)), Math.abs((a.row ?? 0) - (b.row ?? 0)));

/** The master and the player, and a table ready for a combat; both are closed after `play`. */
async function atTable(browser: Browser, name: string, play: (m: Page, p: Page, table: Awaited<ReturnType<typeof tableForCombat>>) => Promise<void>) {
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
  const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 1280, height: 900 } });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `${name} ${Date.now()}`);
    campaignId = table.campaignId;
    await play(m, p, table);
  } finally {
    await endOpenSessionRPC(m, campaignId).catch(() => undefined);
    await master.close();
    await player.close();
  }
}

async function beginAll(m: Page, campaignId: string, start: Encounter): Promise<Encounter> {
  let enc = start;
  for (const c of enc.combatants) {
    enc = await combatRPC(m, 'SubmitInitiative', { campaignId, encounterId: enc.id, combatantId: c.id, d20Face: 10 });
  }
  return combatRPC(m, 'BeginCombat', { campaignId, encounterId: enc.id });
}

test('um NPC marcado "Aliado" entra do lado do grupo, à vista e perto dos personagens', { tag: ['@MR-013', '@RN-21'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await atTable(browser, 'Aliado desde o começo', async (m, p, { campaignId }) => {
    await openSessionPage(m, campaignId);
    await clickStartCombat(m);
    const dialog = m.getByRole('dialog', { name: 'Iniciar combate' });
    await dialog.getByRole('button', { name: 'Mais um Goblin', exact: true }).click();
    await dialog.getByRole('button', { name: 'Mais um Capitão Goblin', exact: true }).click();
    await dialog.getByRole('checkbox', { name: 'Aliado: Goblin', exact: true }).check();
    await dialog.getByRole('button', { name: 'Iniciar combate' }).click();
    await expect(dialog).toBeHidden();

    // On the party's side and shown before any initiative is rolled.
    const setup = await getEncounterRPC(m, campaignId);
    expect(named(setup, 'Goblin').side).toBe('COMBATANT_SIDE_PARTY');
    expect(named(setup, 'Goblin').hidden ?? false).toBe(false);

    const enc = await beginAll(m, campaignId, setup);
    await openSessionPage(p, campaignId);
    await waitForEncounterRevision([p], enc);
    await expect(order(p)).toContainText('Goblin');
    const group = named(enc, 'Pensantus');
    expect(apart(named(enc, 'Goblin'), group)).toBeLessThan(apart(named(enc, 'Capitão Goblin'), group));
  });
});

test('"Revelar os 2" mostra os dois na página que o jogador já tem aberta', { tag: ['@MR-013', '@RN-10'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await atTable(browser, 'Bando revelado', async (m, p, table) => {
    const { campaignId } = table;
    const enc = await beginAll(m, campaignId, await startEncounterRPC(m, table, [{ characterId: table.goblinId, count: 2 }]));
    await openSessionPage(m, campaignId);
    await openSessionPage(p, campaignId);
    await waitForEncounterRevision([m, p], enc);
    await expect(order(p)).toContainText('Pensantus');
    await expect(order(p)).not.toContainText('Goblin');

    await m.getByRole('button', { name: 'Revelar os 2 escondidos aos jogadores' }).click();
    await expect(order(p)).toContainText('Goblin 1');
    await expect(order(p)).toContainText('Goblin 2');
    await expect(m.getByRole('button', { name: 'Esconder de novo Goblin 1 e 2' })).toBeVisible();
  });
});

test('desmarcar "Aliado" não muda o interruptor que o mestre moveu à mão', { tag: ['@MR-013', '@RN-10'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await atTable(browser, 'Escondido à mão', async (m, _p, { campaignId }) => {
    await openSessionPage(m, campaignId);
    await clickStartCombat(m);
    const dialog = m.getByRole('dialog', { name: 'Iniciar combate' });
    await dialog.getByRole('button', { name: 'Mais um Goblin', exact: true }).click();
    const ally = dialog.getByRole('checkbox', { name: 'Aliado: Goblin', exact: true });
    const hidden = dialog.getByRole('switch', { name: 'Escondido no início: Goblin', exact: true });
    // An enemy starts hidden: shown by hand is what no default of an enemy gives back.
    await expect(hidden).toHaveAttribute('aria-checked', 'true');
    await hidden.click();
    await ally.check();
    await ally.uncheck();
    await expect(hidden).toHaveAttribute('aria-checked', 'false');
    await dialog.getByRole('button', { name: 'Iniciar combate' }).click();
    await expect(dialog).toBeHidden();

    const enc = await getEncounterRPC(m, campaignId);
    expect(named(enc, 'Goblin').hidden ?? false).toBe(false);
    expect(named(enc, 'Goblin').side).toBe('COMBATANT_SIDE_ENEMY');
  });
});

test('no telefone, a caixa de "Aliado" começa onde começa o interruptor de baixo', { tag: ['@MR-013'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await atTable(browser, 'Caixa alinhada', async (m, _p, { campaignId }) => {
    await m.setViewportSize({ width: 390, height: 844 });
    await openSessionPage(m, campaignId);
    await clickStartCombat(m);
    const dialog = m.getByRole('dialog', { name: 'Iniciar combate' });
    await dialog.getByRole('button', { name: 'Mais um Goblin', exact: true }).click();
    const track = await dialog.getByRole('switch', { name: 'Escondido no início: Goblin', exact: true }).boundingBox();
    // The drawn box, not the 44px target, which may overhang.
    const box = await dialog.locator('app-npc-row .ally .mark').boundingBox();
    expect(Math.abs(box!.x - track!.x)).toBeLessThanOrEqual(1);
    // A tap on the word itself: the label's own checkbox lies over it, so the tap is made where the word is drawn.
    const word = (await dialog.getByText('Aliado', { exact: true }).boundingBox())!;
    await m.mouse.click(word.x + word.width / 2, word.y + word.height / 2);
    await expect(dialog.getByRole('checkbox', { name: 'Aliado: Goblin', exact: true })).toBeChecked();
  });
});
