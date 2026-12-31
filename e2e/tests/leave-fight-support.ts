import { expect, type Locator, type Page } from '@playwright/test';

import { openOrderRow } from './combat-layout';
import { beginAttackCombatRPC, combatRPC, tableForCombat, type CombatTable, type Encounter } from './combat-support';
import { giveCreatureRPC } from './creatures-support';
import { callRPC } from './support';

// Set-up of "Remover do combate" of a player's character (#1662) for the browser test and the accessibility rows: Pensantus
// with two wolves of his (they come in beside him) in a running fight, on the turn of Goblin 1.

const WOLVES = ['Lobo Cinzento 1', 'Lobo Cinzento 2'] as const;
const faces = { 'Goblin 1': 20, [WOLVES[0]]: 16, [WOLVES[1]]: 14, Pensantus: 10, 'Capitão Goblin': 5, 'Goblin 2': 2 };

export const QUESTION = 'Remover Pensantus e os 2 Lobos Cinzentos do combate?';
export const WAITS_ROLL = 'Falta rolar o dano do Goblin 1 em Pensantus. Role e aplique em “Turno” primeiro.';
export const LOG_LINE = 'Pensantus saiu do combate, com os 2 Lobos Cinzentos';
export const TABLE_LINE = `Pensantus saiu do combate, com ${WOLVES[0]} e ${WOLVES[1]}`;
export const CARD_TITLE = 'Pensantus e os 2 Lobos Cinzentos saíram do combate';
export const CARD_TEXT = 'Os PV e os efeitos ficam com Pensantus. Se Pensantus voltar ao combate, você rola a iniciativa aqui.';

export interface LeaveFight {
  table: CombatTable;
  encounter: Encounter;
}

/** The running fight. The pages must be signed in; neither is left on the session. */
export async function leaveFight(master: Page, player: Page, name: string): Promise<LeaveFight> {
  const table = await tableForCombat(master, player, name);
  for (const wolf of WOLVES) {
    await giveCreatureRPC(master, table.campaignId, table.characterId, 'monster:wolf', wolf);
  }
  const encounter = await beginAttackCombatRPC(master, table, faces);
  expect(encounter.combatants.map((c) => c.label)).toEqual(expect.arrayContaining(['Pensantus', ...WOLVES]));
  return { table, encounter };
}

/** A square beside `who` that no combatant stands on. */
function freeSquareBeside(encounter: Encounter, who: string): { col: number; row: number } {
  const at = encounter.combatants.find((c) => c.label === who)!;
  const taken = new Set(encounter.combatants.map((c) => `${c.col ?? 0},${c.row ?? 0}`));
  const around = [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [-1, -1], [1, -1], [-1, 1]].map(([dc, dr]) => ({ col: (at.col ?? 0) + dc, row: (at.row ?? 0) + dr }));
  return around.find(({ col, row }) => !taken.has(`${col},${row}`))!;
}

/** Goblin 1 steps beside Pensantus and hits him on its turn: the damage waits, still to roll. Returns the pending damage's id. */
export async function goblinHits(master: Page, fight: LeaveFight): Promise<string> {
  const id = (label: string) => fight.encounter.combatants.find((c) => c.label === label)!.id;
  await combatRPC(master, 'MoveCombatant', {
    campaignId: fight.table.campaignId,
    encounterId: fight.encounter.id,
    combatantId: id('Goblin 1'),
    ...freeSquareBeside(fight.encounter, 'Pensantus'),
    forced: true,
  });
  const res = await callRPC(master, 'meurpg.play.v1.CombatService/RollAttack', {
    campaignId: fight.table.campaignId,
    encounterId: fight.encounter.id,
    attackerId: id('Goblin 1'),
    attackKey: 'basic:0',
    targetId: id('Pensantus'),
    idempotencyKey: crypto.randomUUID(),
    d20Face: 20,
  });
  expect(res.ok(), await res.text()).toBeTruthy();
  return ((await res.json()).pendingDamage as { id: string }).id;
}

/** Rolls that damage (typed), and returns the question's new sentence, with the total the server made of it. */
export async function rollDamage(master: Page, fight: LeaveFight, pendingDamageId: string): Promise<string> {
  const res = await callRPC(master, 'meurpg.play.v1.CombatService/RollDamage', {
    campaignId: fight.table.campaignId,
    encounterId: fight.encounter.id,
    pendingDamageId,
    idempotencyKey: crypto.randomUUID(),
    typedSum: 3,
  });
  expect(res.ok(), await res.text()).toBeTruthy();
  const { amount } = (await res.json()).pendingDamage as { amount: number };
  return `Falta aplicar ${amount} de dano em Pensantus. Aplique ou descarte em “Turno” primeiro.`;
}

/** The master applies 1 of it: nothing waits any more. */
export function applyDamage(master: Page, fight: LeaveFight, pendingDamageId: string): Promise<Encounter> {
  return combatRPC(master, 'ApplyPendingDamage', {
    campaignId: fight.table.campaignId,
    encounterId: fight.encounter.id,
    pendingDamageId,
    amount: 1,
  });
}

/** Opens Pensantus's row, "Mais" and "Remover do combate": the question, in place, and its "Remover". */
export async function askToRemove(master: Page): Promise<{ question: Locator; remove: Locator }> {
  await openOrderRow(master, 'Pensantus');
  await master.getByRole('button', { name: 'Mais ações para Pensantus' }).click();
  await master.getByRole('menuitem', { name: 'Remover do combate' }).click();
  const question = master.getByRole('alertdialog', { name: QUESTION });
  return { question, remove: question.getByRole('button', { name: 'Remover', exact: true }) };
}
