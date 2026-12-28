import { expect, type Browser } from '@playwright/test';
import { test } from './diagnostics';

import { beginAttackCombatRPC, combatRPC, tableForCombat } from './combat-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { newSignedInContext, openActionTab, viaTargetList } from './support';

// The turn's options as they are read again (`GetTurnOptions`): what was read before the last change is never an answer.

const OPTIONS = '**/meurpg.play.v1.CombatService/GetTurnOptions';
const READING = 'Lendo as suas opções…';

/** A master and a player with physical dice, in a combat with everyone in plain sight; the faces set who starts. */
async function turnTable(browser: Browser, name: string, faces: Record<string, number>) {
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
  const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, true, true);
  const pref = await p.request.post('/meurpg.campaigns.v1.CampaignService/SetMyDicePreference', {
    data: { campaignId: table.campaignId, preference: 'DICE_PREFERENCE_PHYSICAL' },
    headers: { 'Connect-Protocol-Version': '1' },
  });
  expect(pref.ok()).toBeTruthy();
  const encounter = await beginAttackCombatRPC(m, table, faces);
  const done = async () => {
    await master.close();
    await player.close();
  };
  return { m, p, campaignId: table.campaignId, encounter, done };
}

test('uma ficha de ataque aberta logo depois de um movimento pede os d20 da casa nova', { tag: ['@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, p, campaignId, encounter, done } = await turnTable(browser, 'Ficha após o movimento', { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
  try {
    const moveTo = (col: number, row: number) =>
      combatRPC(m, 'MoveCombatant', { campaignId, encounterId: encounter.id, combatantId: encounter.combatants.find((c) => c.label === 'Pensantus')!.id, col, row });
    // Away from Goblin 1 first. Coming next to it provokes nothing, leaving its reach would open an attack on the player.
    const away = await moveTo(3, 9);
    await openSessionPage(p, campaignId);
    await waitForEncounterRevision(p, away);
    await openActionTab(p, 'Ataques');

    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => (release = resolve));
    await p.route(OPTIONS, async (route) => {
      await gate;
      await route.continue();
    });
    // Next to it, while the options of the new square are held: a ranged attack has disadvantage, two d20.
    // A move alone brings the page no new revision: its question for the options says that it has the new square.
    await Promise.all([p.waitForRequest(OPTIONS), moveTo(8, 9)]);
    await p.getByRole('region', { name: 'O que você pode fazer' }).getByRole('button', { name: /^Atacar com Raio de Fogo/ }).click();
    const sheet = p.getByRole('dialog', { name: /Atacar com Raio de Fogo/ });
    await viaTargetList(p, sheet);
    await sheet.locator('label', { hasText: 'Goblin 1' }).click();
    await expect(sheet.getByText(READING)).toBeVisible();

    release();
    await expect(sheet.getByText(READING)).toHaveCount(0);
    await sheet.getByRole('button', { name: 'Digitar o resultado' }).click();
    await sheet.getByLabel('Primeiro d20').fill('12');
    await sheet.getByLabel('Segundo d20').fill('9');
    await sheet.getByRole('button', { name: /^Confirmar/ }).click();
    // The server takes the pair: the sheet tells what the attack did.
    await expect(sheet.getByText(/Acertou|Crítico|Errou/).first()).toBeVisible();
  } finally {
    await done();
  }
});

test('na troca de vez com a leitura falhando, a página diz que está lendo e não que não é a sua vez', { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, p, campaignId, encounter, done } = await turnTable(browser, 'Troca de vez sem resposta', { 'Capitão Goblin': 20, Pensantus: 15, 'Goblin 1': 5, 'Goblin 2': 4 });
  try {
    // The options of the NPC's turn are on the page before the reads fail: they are the old ones that must not be shown.
    const first = p.waitForResponse((r) => r.url().endsWith('/GetTurnOptions') && r.ok());
    await openSessionPage(p, campaignId);
    await (await first).finished();
    await expect(p.getByRole('heading', { name: /Capitão Goblin/ }).first()).toBeVisible();
    await p.route(OPTIONS, (route) => route.abort('failed'));
    await waitForEncounterRevision(p, await combatRPC(m, 'EndTurn', { campaignId, encounterId: encounter.id, expectedCombatantId: encounter.currentCombatantId }));

    await expect(p.getByRole('heading', { name: 'Sua vez, Pensantus' })).toBeVisible();
    await expect(p.getByRole('complementary', { name: 'Ações' }).getByText(READING)).toBeVisible();
    await expect(p.locator('app-move-row').getByText(READING)).toBeVisible();
    await expect(p.getByText('Não é a sua vez')).toHaveCount(0);

    // The network answers again: the failed read is asked again by itself.
    await p.unroute(OPTIONS);
    await openActionTab(p, 'Ataques');
    await expect(p.getByRole('button', { name: /^Atacar com Raio de Fogo/ })).toBeEnabled();
    await expect(p.getByText('Não é a sua vez')).toHaveCount(0);
  } finally {
    await done();
  }
});
