import { expect, type Browser, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { beginAttackCombatRPC, combatRPC, tableForCombat } from './combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { proneRPC } from './move-ways-support';
import { waitForEncounterRevision } from './revision-support';
import { newSignedInContext } from './support';

// The opportunity attack typed with physical dice (RN-21): the server says the mode of each offered attack, and the sheet asks one
// d20 or the pair. A prone creature that leaves a reach is attacked with advantage from within 1.5 m.

const phone = { width: 390, height: 844 };
const adjacent: Record<string, [number, number]> = { 'Capitão Goblin': [6, 7], 'Goblin 1': [9, 9], 'Goblin 2': [14, 10] };

/** A table with Pensantus beside the Capitão, the one of `first` on turn, and the combat on both screens. */
async function beside(browser: Browser, name: string, first: 'Pensantus' | 'Capitão Goblin', playerViewport = phone) {
  const master = await newSignedInContext(browser, 'Mestre Teste');
  const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: playerViewport });
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, true, true);
  const second = first === 'Pensantus' ? 'Capitão Goblin' : 'Pensantus';
  const begun = await beginAttackCombatRPC(m, table, { [first]: 20, [second]: 15, 'Goblin 1': 5, 'Goblin 2': 4 }, adjacent);
  const { campaignId } = table;
  await openSessionPage(m, campaignId);
  await openSessionPage(p, campaignId);
  /** The master moves `label` to the square, out of the other's reach. */
  const walk = async (label: string, col: number, row: number) => {
    await proneRPC(m, campaignId, label);
    const combatantId = begun.combatants.find((c) => c.label === label)!.id;
    await waitForEncounterRevision([m, p], await combatRPC(m, 'MoveCombatant', { campaignId, encounterId: begun.id, combatantId, col, row }));
  };
  const done = async () => {
    await endOpenSessionRPC(m, campaignId);
    await master.close();
    await player.close();
  };
  return { m, p, walk, done };
}

/** Types the pair of a roll with advantage, and reads that the higher one counted. */
async function typePair(page: Page, sheet: Locator): Promise<void> {
  const why = sheet.getByRole('list', { name: 'Por que o app sugere Vantagem' });
  await expect(why).toContainText('Vantagem');
  await expect(why).toContainText('Derrubado');
  await sheet.getByRole('button', { name: 'Digitar o resultado' }).click();
  await sheet.getByLabel('Primeiro d20').fill('2');
  await sheet.getByLabel('Segundo d20').fill('3');
  await sheet.getByRole('button', { name: 'Confirmar' }).click();
  await expect(page.getByRole('group', { name: '2 descartado, 3 vale' })).toBeVisible();
}

test('o jogador digita o par de um ataque de oportunidade com vantagem, no celular', { tag: ['@MR-034', '@RN-21'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { p, walk, done } = await beside(browser, 'Par do jogador', 'Capitão Goblin');
  try {
    // Pensantus stands at 5,7: one square, crawling, takes the Capitão out of his reach.
    await walk('Capitão Goblin', 7, 7);
    await p.getByRole('alertdialog', { name: 'Ataque de oportunidade' }).getByRole('button', { name: 'Atacar com Adaga' }).click();
    await typePair(p, p.getByRole('dialog', { name: 'Ataque de oportunidade com Adaga' }));
  } finally {
    await done();
  }
});

test('o mestre digita o par do ataque de oportunidade de um NPC com vantagem', { tag: ['@MR-034', '@RN-21'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, walk, done } = await beside(browser, 'Par do mestre', 'Pensantus');
  try {
    await walk('Pensantus', 3, 7);
    await m.getByRole('group', { name: 'Ataque de oportunidade de Capitão Goblin' }).getByRole('button', { name: 'Atacar com Cimitarra' }).click();
    // From a tablet up the dialog is named by its title, which changes while the dice are typed.
    await typePair(m, m.getByRole('dialog', { name: /^(Ataque de oportunidade · Cimitarra|Digite o resultado do dado)$/ }));
  } finally {
    await done();
  }
});
