import { expect, type Locator, type Page } from '@playwright/test';

import { openTurn } from './combat-layout';
import { beginAttackCombatRPC, tableForCombat, type CombatTable, type Encounter } from './combat-support';

// Set-up of a hidden creature's attack (#1916) for the browser test and the accessibility rows: the SRD's goblin ("Goblin 3",
// with its bow), hidden and with nobody beside it, is first in the order and shoots Pensantus, the player's character.

export const SNEAK = 'Goblin 3';
export const REASON = `Pensantus não vê o ${SNEAK}, que você escondeu`;
export const REMINDER = 'Quem ataca revela onde está.';
export const REVEAL = `Revelar ${SNEAK}`;
export const KEEP = 'Manter escondido';

const faces = { [SNEAK]: 20, Pensantus: 10, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 2 };
const squares: Record<string, [number, number]> = { [SNEAK]: [15, 4], 'Capitão Goblin': [11, 5], 'Goblin 1': [9, 9], 'Goblin 2': [14, 10] };

export interface HiddenFight {
  table: CombatTable;
  encounter: Encounter;
}

/** A running fight on the hidden goblin's turn. The pages must be signed in; neither is left on the session. */
export async function hiddenAttackFight(master: Page, player: Page, name: string): Promise<HiddenFight> {
  const table = await tableForCombat(master, player, name);
  const encounter = await beginAttackCombatRPC(master, table, faces, squares, [SNEAK], ['monster:goblin']);
  expect(encounter.combatants.find((c) => c.id === encounter.currentCombatantId)?.label).toBe(SNEAK);
  return { table, encounter };
}

/** The master's card of the hidden goblin's turn. */
export function sneakCard(master: Page): Locator {
  return master.getByRole('region', { name: new RegExp(`^(Ações do|Vez do) ${SNEAK}$`) });
}

/** One of the three modes of "Como rolar o d20": its radio and the label a person taps. */
export function rollMode(card: Locator, word: 'Normal' | 'Vantagem') {
  const modes = card.getByRole('radiogroup', { name: 'Como rolar o d20' });
  const radio = modes.getByRole('radio', { name: new RegExp(`^${word}`) });
  return { radio, label: modes.locator('label').filter({ has: card.page().getByRole('radio', { name: new RegExp(`^${word}`) }) }) };
}

/** Opens the card's folded "Como rolar o d20". */
export function openRollMode(card: Locator): Promise<void> {
  return card.getByRole('button', { name: /^Como rolar o d20/ }).click();
}

/** On the card, the bow and Pensantus as the target. */
export async function aimBowAtPensantus(master: Page): Promise<Locator> {
  await openTurn(master);
  const card = sneakCard(master);
  await card.locator('label', { hasText: 'Arco curto' }).click();
  await card.getByRole('combobox', { name: 'Alvo' }).click();
  await master.getByRole('option', { name: /^Pensantus/ }).click();
  return card;
}

/** Types the two d20 of the advantage and reads the verdict on the result. */
async function typeAdvantage(card: Locator, first: string, second: string, verdict: 'Acertou' | 'errou'): Promise<void> {
  await card.getByRole('button', { name: 'Digitar o resultado' }).click();
  await card.getByLabel('Primeiro d20').fill(first);
  await card.getByLabel('Segundo d20').fill(second);
  await card.getByRole('button', { name: 'Confirmar', exact: true }).click();
  await expect(card.locator('app-npc-result')).toContainText(verdict);
}

/** Both high enough to hit. */
export function typeHit(card: Locator): Promise<void> {
  return typeAdvantage(card, '17', '16', 'Acertou');
}

/** Both low enough to miss. */
export function typeMiss(card: Locator): Promise<void> {
  return typeAdvantage(card, '2', '3', 'errou');
}
