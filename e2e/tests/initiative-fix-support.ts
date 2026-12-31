import { expect, type BrowserContext, type Locator, type Page } from '@playwright/test';

import { beginAttackCombatRPC, combatRPC, tableForCombat, type CombatTable, type Encounter } from './combat-support';
import { endOpenSessionRPC } from './live-session-support';

// Set-up of "Corrigir iniciativa" (#1668) for the browser test and the accessibility rows. The d20 faces give a fight with
// no tie: the Capitão 21, Goblin 1 15, Pensantus 9 (1d20 (6) + 3) and Goblin 2 3. With Goblin 1 on turn, 11 keeps
// Pensantus after it (worth at once) and 19 would take him before it (it waits for the next round).

const faces = { 'Capitão Goblin': 18, 'Goblin 1': 15, Pensantus: 6, 'Goblin 2': 3 };

export interface InitiativeFight {
  table: CombatTable;
  encounter: Encounter;
  pensantusId: string;
}

/** A running fight on its first turn, in that order. The pages must be signed in; neither is left on the session. */
export async function initiativeFight(master: Page, player: Page, name: string): Promise<InitiativeFight> {
  const table = await tableForCombat(master, player, name);
  const encounter = await beginAttackCombatRPC(master, table, faces);
  const totals = Object.fromEntries(encounter.combatants.map((c) => [c.label, c.initiative]));
  expect(totals).toEqual({ 'Capitão Goblin': 21, 'Goblin 1': 15, Pensantus: 9, 'Goblin 2': 3 });
  return { table, encounter, pensantusId: encounter.combatants.find((c) => c.label === 'Pensantus')!.id };
}

/** Who is on turn: one label, or the labels of a joint turn together. */
export function onTurn(encounter: Encounter): string {
  const ids = encounter.turnGroupIds?.length ? encounter.turnGroupIds : [encounter.currentCombatantId];
  return ids.map((id) => encounter.combatants.find((c) => c.id === id)?.label).join(' e ');
}

/** Writes down who is on turn in `acted`, then the master ends that turn. */
export async function takeTurn(master: Page, campaignId: string, encounter: Encounter, acted: string[]): Promise<Encounter> {
  acted.push(onTurn(encounter));
  return combatRPC(master, 'EndTurn', {
    campaignId,
    encounterId: encounter.id,
    expectedCombatantId: encounter.currentCombatantId,
    discardPendingDamage: true,
  });
}

/** `takeTurn` until the round changes: `acted` gets every turn from the one running to the round's last. */
export async function finishRound(master: Page, campaignId: string, encounter: Encounter, acted: string[]): Promise<Encounter> {
  let enc = encounter;
  for (let i = 0; i < 8 && enc.round === encounter.round; i++) {
    enc = await takeTurn(master, campaignId, enc, acted);
  }
  expect(enc.round).toBe((encounter.round ?? 0) + 1);
  return enc;
}

/** Plays round 1 and the Capitão's turn of round 2: the fight stands in round 2, on Goblin 1. */
export async function toGoblinTurnOfRoundTwo(master: Page, campaignId: string, encounter: Encounter): Promise<Encounter> {
  const second = await finishRound(master, campaignId, encounter, []);
  const goblins = await takeTurn(master, campaignId, second, []);
  expect([goblins.round, onTurn(goblins)]).toEqual([2, 'Goblin 1']);
  return goblins;
}

/** Ends the campaign's session, when the test got as far as making one, and closes both contexts. */
export async function closeFight(master: Page, campaignId: string, contexts: BrowserContext[]): Promise<void> {
  if (campaignId) {
    await endOpenSessionRPC(master, campaignId);
  }
  await Promise.all(contexts.map((context) => context.close()));
}

/** A combatant's row in the master's order. */
export function orderRow(master: Page, combatantId: string): Locator {
  return master.locator(`app-order-list [data-combatant="${combatantId}"]`);
}

/** The dialog "Corrigir a iniciativa de Pensantus": its field and the server's line. */
export function correctionDialog(master: Page) {
  const dialog = master.getByRole('dialog', { name: 'Corrigir a iniciativa de Pensantus' });
  return {
    dialog,
    field: dialog.getByRole('spinbutton', { name: 'Total da iniciativa · o d20 com o bônus' }),
    line: dialog.getByRole('status').getByRole('paragraph'),
  };
}

export const LINE_AT_ONCE = 'Vale agora. Pensantus fica entre o Goblin 1 e o Goblin 2.';
export const LINE_NEXT_ROUND = 'Vale a partir da rodada 3. Pensantus fica entre o Capitão Goblin e o Goblin 1. Esse lugar já passou.';
export const NOTICE_WAITING = 'O mestre corrigiu sua iniciativa para 19. Vale a partir da rodada 3; até lá, continua 9.';
export const LOG_LINE = 'Pensantus teve a iniciativa corrigida pelo mestre, de 9 para 19, a partir da rodada 3';
