import { expect, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { brisa, brisaSheet, getEncounterRPC } from './combat-support';
import { dalva, dalvaSheet, fightTable, joinRPC, latePlayer, nearTheSpikes, openAdding, readiedHealingRPC, readiedHitRPC, secondInTheSpikesRPC, spikesRPC } from './fight-goes-on-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';

// A damage that waits for its player off the turn (#948, #1624): the turn card says it, its button opens the sheet at the
// damage, and the damage is rolled without anybody's turn stopping.

const hitPointsOf = async (m: Page, campaignId: string, label: string): Promise<number> =>
  (await getEncounterRPC(m, campaignId)).combatants.find((c) => c.label === label)!.hitPointsCurrent!;

test('fora da vez, o jogador rola pelo aviso o dano do ataque preparado', { tag: ['@RN-31', '@RN-02'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await fightTable(browser, 'Aviso do dano preparado');
  const { m, p, campaignId } = t;
  try {
    await readiedHitRPC(t);
    await openSessionPage(p, campaignId); // after the hit: no sheet is open
    await expect(p.getByRole('dialog')).toHaveCount(0);
    const notice = p.getByTestId('owed-damage');
    await expect(notice).toContainText('Falta rolar o dano');
    await expect(notice).toContainText('Espada longa em Goblin 1');
    const before = await hitPointsOf(m, campaignId, 'Goblin 1');
    await notice.getByRole('button', { name: 'Rolar o dano' }).click();
    const sheet = p.getByRole('dialog');
    await sheet.getByRole('button', { name: /^Rolar .+ no app$/ }).click();
    await expect.poll(() => hitPointsOf(m, campaignId, 'Goblin 1')).toBeLessThan(before);
    await sheet.getByRole('button', { name: 'Fechar' }).last().click();
    await expect(sheet).toHaveCount(0);
    await expect(notice).toHaveCount(0);
    await expect(p.getByRole('heading', { name: 'Vez do Capitão Goblin' })).toBeVisible();
  } finally {
    await t.done();
  }
});

test('fora da vez, a jogadora rola pelo aviso o dano de Crescer Espinhos', { tag: ['@RN-37', '@RN-02'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await fightTable(browser, 'Aviso dos espinhos', {}, { build: dalva, sheet: dalvaSheet }, nearTheSpikes);
  const { m, p, campaignId } = t;
  try {
    await openSessionPage(p, campaignId);
    await spikesRPC(t);
    const notice = p.getByTestId('owed-damage');
    await expect(notice).toContainText('Crescer Espinhos em Capitão Goblin: 4d4');
    // One notice for the spell, a line for each creature that walked in it.
    await secondInTheSpikesRPC(t);
    await expect(notice).toHaveCount(1);
    await expect(notice).toContainText('Crescer Espinhos em Goblin 1: 2d4');
    const captain = await hitPointsOf(m, campaignId, 'Capitão Goblin');
    const goblin = await hitPointsOf(m, campaignId, 'Goblin 1');
    await notice.getByRole('button', { name: 'Rolar o dano' }).click();
    const sheet = p.getByRole('dialog');
    await sheet.getByRole('button', { name: /^Rolar .+ no app$/ }).click();
    await expect.poll(() => hitPointsOf(m, campaignId, 'Capitão Goblin')).toBeLessThan(captain);
    await expect.poll(() => hitPointsOf(m, campaignId, 'Goblin 1')).toBeLessThan(goblin);
    await sheet.getByRole('button', { name: 'Fechar' }).last().click();
    await expect(sheet).toHaveCount(0);
    await expect(notice).toHaveCount(0);
    await expect(p.getByRole('heading', { name: 'Vez do Goblin 1' })).toBeVisible();
  } finally {
    await t.done();
  }
});

test('fora da vez, a jogadora rola pelo aviso a cura que preparou', { tag: ['@RN-31', '@RN-02'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await fightTable(browser, 'Aviso da cura', {}, { build: brisa, sheet: brisaSheet });
  const { p, campaignId } = t;
  try {
    await readiedHealingRPC(t);
    await openSessionPage(p, campaignId);
    const notice = p.getByTestId('owed-damage');
    await expect(notice).toContainText('Falta rolar a cura');
    await expect(notice).toContainText('Curar Ferimentos em Brisa');
    await notice.getByRole('button', { name: 'Rolar a cura' }).click();
    const sheet = p.getByRole('dialog');
    await sheet.getByRole('button', { name: /^Rolar .+ no app$/ }).click();
    await sheet.getByRole('button', { name: 'Fechar' }).last().click();
    await expect(notice).toHaveCount(0);
  } finally {
    await t.done();
  }
});

test('o mestre põe no combate em andamento a personagem de quem chegou depois', { tag: ['@RN-19'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await fightTable(browser, 'Quem chega depois');
  const { m, campaignId } = t;
  const late = await latePlayer(browser, t);
  try {
    const dialog = await openAdding(m, campaignId);
    // Only who is out of the fight is offered, and nobody comes marked.
    await expect(dialog.getByText('Toren', { exact: true })).toHaveCount(0);
    const brisaBox = dialog.getByRole('checkbox', { name: /Brisa/ });
    await expect(brisaBox).not.toBeChecked();
    await expect(dialog.getByText('0 de 1 entra no combate')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Adicionar', exact: true })).toHaveAccessibleDescription('Escolha quem entra.');
    await brisaBox.check();
    await dialog.getByRole('button', { name: 'Adicionar 1 personagem' }).click();
    await expect(dialog).toHaveCount(0);
    const enc = await getEncounterRPC(m, campaignId);
    expect(enc.combatants.at(-1)!.label).toBe('Brisa');
    expect(enc.combatants.at(-1)!.initiative).toBeUndefined();
    expect(enc.currentCombatantId).toBe(t.enc.currentCombatantId);
    // She is no longer offered.
    await expect((await openAdding(m, campaignId)).getByText('Nenhum personagem do grupo para entrar.')).toBeVisible();
  } finally {
    await late.close();
    await t.done();
  }
});

test('quem já entrou por outra tela é recusado com o nome, e o diálogo lê o grupo de novo', { tag: ['@RN-19'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await fightTable(browser, 'Quem já entrou');
  const { m, campaignId } = t;
  const late = await latePlayer(browser, t);
  try {
    const dialog = await openAdding(m, campaignId);
    await dialog.getByRole('checkbox', { name: /Brisa/ }).check();
    await waitForEncounterRevision(m, await joinRPC(t, late.characterId));
    await dialog.getByRole('button', { name: 'Adicionar 1 personagem' }).click();
    await expect(dialog.getByRole('alert')).toHaveText(/Brisa já está no combate\. Nada foi mudado\./);
    await expect(dialog.getByRole('checkbox', { name: /Brisa/ })).toHaveCount(0);
    await expect(dialog.getByText('Nenhum personagem do grupo para entrar.')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Adicionar', exact: true })).toBeVisible();
    expect((await getEncounterRPC(m, campaignId)).combatants.filter((c) => c.label === 'Brisa')).toHaveLength(1);
  } finally {
    await late.close();
    await t.done();
  }
});
