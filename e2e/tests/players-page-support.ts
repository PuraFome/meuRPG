import { expect, type Browser, type Locator, type Page } from '@playwright/test';

import { rollsTable, pipo, vex, type RollsTable } from './combat-rolls-support';
import { combatRPC, getEncounterRPC, toren, pensantusAttacks } from './combat-support';
import { warlockBuild, warlockSheet } from './levelup-support';
import { openSessionPage } from './live-session-support';
import { callRPC, pensantus, viaTargetList } from './support';

// The player's own page in a fight (#1920): what the table waits of them and what a hit does. Used by its spec and its accessibility rows.

export type Look = { colorScheme?: 'light' | 'dark'; playerWidth?: number };

/** The Capitão has the first turn, so Vex reads the fight from off the turn. */
export const vexFaces = { 'Capitão Goblin': 20, Vex: 10, 'Goblin 1': 5, 'Goblin 2': 4 };

export const vexTable = (browser: Browser, name: string, look: Look = {}) => rollsTable(browser, name, vex, { weaponKeys: ['equipment:rapier'] }, vexFaces, look);

// Without Escudo: its reaction would hold the damage.
const noShield = { ...pensantusAttacks, preparedSpellKeys: pensantusAttacks.preparedSpellKeys.filter((key) => key !== 'spell:shield') };

/** Vex with a wolf of theirs in the fight, which plays after them: the page opens the wolf's tab on its turn. */
export const wolfTable = (browser: Browser, name: string, look: Look = {}, who = vex.name) => rollsTable(browser, name, { ...vex, name: who }, { weaponKeys: ['equipment:rapier'] }, { 'Capitão Goblin': 20, [who]: 15, 'Lobo Cinzento': 10, 'Goblin 1': 5, 'Goblin 2': 4 }, look, { creature: { key: 'monster:wolf', name: 'Lobo Cinzento' } });

/** A wizard with slots in Vex's place: a caster's line of numbers wraps. */
export const wizardTable = (browser: Browser, name: string, level = 3) => rollsTable(browser, name, { ...pensantus, level }, noShield, { 'Capitão Goblin': 20, Pensantus: 10, 'Goblin 1': 5, 'Goblin 2': 4 });

/** The wizard with a wolf of theirs, which plays after them. */
export const wizardWolfTable = (browser: Browser, name: string) => rollsTable(browser, name, pensantus, noShield, { 'Capitão Goblin': 20, Pensantus: 15, 'Lobo Cinzento': 10, 'Goblin 1': 5, 'Goblin 2': 4 }, {}, { creature: { key: 'monster:wolf', name: 'Lobo Cinzento' } });

const warlock = { ...warlockBuild(5), name: 'Brasa' };
const blasts = warlockSheet[5].featureChoiceKeys.map((key) => key.replace('devils-sight', 'repelling-blast'));

/** A warlock on their own turn, with two beams of Rajada Mística, each of which may push (Explosão Repulsiva). */
export const beamsTable = (browser: Browser, name: string, look: Look = {}) => rollsTable(browser, name, warlock, { ...warlockSheet[5], featureChoiceKeys: blasts }, { Brasa: 20, 'Capitão Goblin': 10, 'Goblin 1': 5, 'Goblin 2': 4 }, look);

/** One beam of Rajada Mística at the Capitão, typed from the page (Goblin 1 stands beside, so two d20), and its sheet closed. */
export async function fireBeam(p: Page, face: number): Promise<void> {
  await p.getByRole('button', { name: /Atacar com Rajada Mística/ }).first().click();
  const sheet = p.getByRole('dialog');
  await viaTargetList(p, sheet);
  await sheet.locator('label', { hasText: 'Capitão Goblin' }).click();
  await sheet.getByRole('button', { name: 'Digitar o resultado' }).click();
  for (const die of ['Primeiro d20', 'Segundo d20']) {
    await sheet.getByLabel(die).fill(String(face));
  }
  await sheet.getByRole('button', { name: /^Confirmar/ }).click();
  if (face > 10) {
    await sheet.getByRole('button', { name: /^Rolar \d+d\d+ no app$/ }).click();
    await expect(sheet.getByTestId('rider-left')).toContainText('Falta decidir');
  }
  await sheet.getByRole('button', { name: /Voltar à sua vez|^Fechar$/ }).last().click();
  await expect(sheet).toHaveCount(0);
}

/** Goblin 1, which stands beside the player's character (`target`), hits them as a reaction (so it works off its turn) and the master applies `amount`. `faces` are the
 * d20s the master types: two against one who is down. */
export async function goblinHits(t: Pick<RollsTable, 'm' | 'campaignId'>, amount = 5, target = 'Vex', faces = [19]): Promise<void> {
  const enc = await getEncounterRPC(t.m, t.campaignId);
  const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
  const scope = { campaignId: t.campaignId, encounterId: enc.id };
  const hit = await callRPC(t.m, 'meurpg.play.v1.CombatService/RollAttack', { ...scope, attackerId: id('Goblin 1'), attackKey: 'basic:0', targetId: id(target), idempotencyKey: crypto.randomUUID(), d20Faces: faces, asReaction: true });
  expect(hit.ok(), await hit.text()).toBeTruthy();
  const pendingDamageId = ((await hit.json()).pendingDamage as { id: string }).id;
  const rolled = await callRPC(t.m, 'meurpg.play.v1.CombatService/RollDamage', { ...scope, pendingDamageId, idempotencyKey: crypto.randomUUID(), typedSum: 3 });
  expect(rolled.ok(), await rolled.text()).toBeTruthy();
  await combatRPC(t.m, 'ApplyPendingDamage', { ...scope, pendingDamageId, idempotencyKey: crypto.randomUUID(), amount });
}

/** Vex's rapier hits Goblin 1 on their own turn and the damage is left to roll: the turn cannot end (#1917). */
export async function vexHitsGoblin(t: Pick<RollsTable, 'p' | 'campaignId'>): Promise<void> {
  const enc = await getEncounterRPC(t.p, t.campaignId);
  const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
  const swing = await callRPC(t.p, 'meurpg.play.v1.CombatService/RollAttack', { campaignId: t.campaignId, encounterId: enc.id, attackerId: id('Vex'), attackKey: 'equipment:rapier', targetId: id('Goblin 1'), idempotencyKey: crypto.randomUUID(), d20Face: 19 });
  expect(swing.ok(), await swing.text()).toBeTruthy();
}

/** A halfling's attack rolled a 1: "Tirou 1: rolar de novo?" waits for the player, beside a second player who is not asked. */
export async function askedTable(browser: Browser, name: string, look: Look = {}): Promise<RollsTable> {
  const t = await rollsTable(browser, name, pipo, { weaponKeys: ['equipment:battleaxe'] }, { Pipo: 20, 'Goblin 1': 15, 'Capitão Goblin': 5, 'Goblin 2': 4 }, look, { ally: { build: toren, col: 7, row: 9 } });
  const enc = await getEncounterRPC(t.m, t.campaignId);
  const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
  const swing = await callRPC(t.p, 'meurpg.play.v1.CombatService/RollAttack', { campaignId: t.campaignId, encounterId: enc.id, attackerId: id('Pipo'), attackKey: 'equipment:battleaxe', targetId: id('Goblin 1'), idempotencyKey: crypto.randomUUID(), d20Face: 1 });
  expect(swing.ok(), await swing.text()).toBeTruthy();
  return t;
}

/** Opens the session page, where the question's sheet opens by itself, and closes it unanswered. */
export async function closeQuestion(p: Page, campaignId: string): Promise<void> {
  await openSessionPage(p, campaignId);
  const sheet = p.getByRole('dialog', { name: /Atacar com Machado de batalha/ });
  await expect(sheet.getByRole('heading', { name: 'Tirou 1: rolar de novo?' })).toBeVisible();
  await sheet.getByRole('button', { name: 'Fechar' }).first().click();
  await expect(sheet).toHaveCount(0);
}

export const nav = (p: Page): Locator => p.getByRole('navigation', { name: 'Seções da sessão' });

/** The strip of the screen in sight ("Conversa" or "Ficha"). */
export const stripOf = (p: Page): Locator => p.locator('app-table-strip app-waiting-strip:visible');

export const blockOf = (p: Page): Locator => p.locator('app-own-numbers.block');

export const lineOf = (p: Page): Locator => p.locator('app-own-numbers:not(.block)');

export async function heightOf(part: Locator): Promise<number> {
  await expect(part).toBeVisible();
  return Math.round((await part.boundingBox())!.height);
}
