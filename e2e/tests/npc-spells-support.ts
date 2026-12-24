import { expect, type Browser, type BrowserContext, type Locator, type Page } from '@playwright/test';

import { combatRPC, getEncounterRPC, passTurnsToAndWait, tableForCombat, type CombatTable, type Encounter } from './combat-support';
import { openTurn } from './combat-layout';
import { createEntryRPC } from './content-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { npcCardOf } from './master-warning-support';
import { beginPlacedCombatRPC, createCreatureNpcRPC } from './rests-support';
import { waitForEncounterRevision } from './revision-support';
import { beginTheatreRPC, startTheatreRPC } from './theatre-support';
import { callRPC, newSignedInContext } from './support';

// Setup for the specs of an NPC's spells in a fight (MR-014, RN-22): SRD casters made into NPCs through the API. The Cult
// Fanatic ("Fanático") has cantrips and slots of the 1st and 2nd level, the Mage ("Arcanista") an area spell it can upcast,
// the Drow ("Vigia") innate casting. What is under test is the card, the cast sheet and what the player is asked.

export interface SpellsTable {
  m: Page;
  p: Page;
  campaignId: string;
  table: CombatTable;
  encounter: Encounter;
  done: () => Promise<void>;
}

interface Look {
  width: number;
  /** 900 on a computer and 844 on a phone, unless said. */
  height?: number;
  colorScheme: 'light' | 'dark';
}

/** The two signed-in pages and a table with Pensantus; `grid` false is the table of a fight without a map. */
async function openTable(browser: Browser, name: string, look: Look, grid: boolean) {
  const master: BrowserContext = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: look.width, height: look.height ?? (look.width >= 768 ? 900 : 844) }, colorScheme: look.colorScheme });
  const player: BrowserContext = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 }, colorScheme: look.colorScheme });
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, grid);
  const done = async () => {
    await endOpenSessionRPC(m, table.campaignId);
    await master.close();
    await player.close();
  };
  return { m, p, table, campaignId: table.campaignId, done };
}

const fanatic = (m: Page, campaignId: string) => createCreatureNpcRPC(m, campaignId, 'monster:cult-fanatic', 'Fanático');

/**
 * A fight with a map: the Fanático (on turn), the Arcanista, the Vigia and Pensantus. The Arcanista stands 24 m from the
 * Fanático, past the reach of its Counterspell, so no cast of the Fanático waits for a reaction. Pensantus's Wisdom save
 * cannot pass (`weakenWisdomRPC`), so what a Hold Person leaves on the screen is the same on every run.
 */
export async function mapFight(browser: Browser, name: string, look: Look): Promise<SpellsTable> {
  const t = await openTable(browser, name, look, true);
  await weakenWisdomRPC(t.m, t.table);
  const npcs = [
    await fanatic(t.m, t.campaignId),
    await createCreatureNpcRPC(t.m, t.campaignId, 'monster:mage', 'Arcanista'),
    await createCreatureNpcRPC(t.m, t.campaignId, 'monster:drow', 'Vigia'),
  ];
  const encounter = await beginPlacedCombatRPC(
    t.m,
    t.table,
    npcs,
    { Fanático: 20, Arcanista: 15, Vigia: 10, Pensantus: 1 },
    { Fanático: [2, 7], Pensantus: [3, 7], Arcanista: [18, 7], Vigia: [18, 2] },
  );
  return { ...t, encounter };
}

/** A fight with a map of the Arquimago (on turn, twenty spells to list) and Pensantus. */
export async function archmageFight(browser: Browser, name: string, look: Look): Promise<SpellsTable> {
  const t = await openTable(browser, name, look, true);
  const npc = await createCreatureNpcRPC(t.m, t.campaignId, 'monster:archmage', 'Arquimago');
  const encounter = await beginPlacedCombatRPC(t.m, t.table, [npc], { Arquimago: 20, Pensantus: 1 }, { Arquimago: [2, 7], Pensantus: [3, 7] });
  return { ...t, encounter };
}

/** A fight without a map, the Fanático on turn. */
export async function theatreFight(browser: Browser, name: string, look: Look): Promise<SpellsTable> {
  const t = await openTable(browser, name, look, false);
  const npc = await fanatic(t.m, t.campaignId);
  const started = await startTheatreRPC(t.m, t.table, [{ characterId: npc, count: 1, hidden: false }]);
  const encounter = await beginTheatreRPC(t.m, t.table, started, { Fanático: 20, Pensantus: 1 });
  return { ...t, encounter };
}

/**
 * A fight with a map for the standard actions of an NPC: the Batedor (a hobgoblin, on turn) and the Bruto (an orc) side by
 * side, two creatures with attacks, and Pensantus 7.5 m from the Batedor. The player's page is on a phone at every width.
 */
export async function standardFight(browser: Browser, name: string, look: Look): Promise<SpellsTable> {
  const t = await openTable(browser, name, look, true);
  const npcs = [
    await createCreatureNpcRPC(t.m, t.campaignId, 'monster:hobgoblin', 'Batedor'),
    await createCreatureNpcRPC(t.m, t.campaignId, 'monster:orc', 'Bruto'),
  ];
  const encounter = await beginPlacedCombatRPC(t.m, t.table, npcs, { Batedor: 20, Bruto: 15, Pensantus: 1 }, { Batedor: [2, 7], Bruto: [3, 7], Pensantus: [7, 7] });
  return { ...t, encounter };
}

/**
 * A fight with a map of the Fanático (on turn) and Pensantus beside it, whose Wisdom save cannot pass: the table's own
 * feat takes 30 off it, against the Fanático's DC of 11.
 */
export async function holdFight(browser: Browser, name: string): Promise<SpellsTable> {
  const t = await openTable(browser, name, { width: 1280, colorScheme: 'light' }, true);
  await weakenWisdomRPC(t.m, t.table);
  const npc = await fanatic(t.m, t.campaignId);
  const encounter = await beginPlacedCombatRPC(t.m, t.table, [npc], { Fanático: 20, Pensantus: 1 }, { Fanático: [2, 7], Pensantus: [3, 7] });
  return { ...t, encounter };
}

async function weakenWisdomRPC(master: Page, table: CombatTable): Promise<void> {
  const { campaignId, characterId } = table;
  const feat = await createEntryRPC(master, campaignId, 'tableFeat', {
    namePt: 'Vontade Frouxa',
    descPt: ['A sua força de vontade cede a qualquer pressão.'],
    effects: [{ type: 'modifier', target: 'save.wis', mode: 'add', value: '-30' }],
  });
  const got = await callRPC(master, 'meurpg.characters.v1.CharacterService/GetCharacter', { campaignId, characterId });
  expect(got.ok(), await got.text()).toBeTruthy();
  const character = (await got.json()).character as { name: string; revision: number; sheet: { full: { featKeys?: string[] } } };
  const res = await callRPC(master, 'meurpg.characters.v1.CharacterService/UpdateCharacter', {
    campaignId,
    characterId,
    revision: character.revision,
    name: character.name,
    sheet: { full: { ...character.sheet.full, featKeys: [...(character.sheet.full.featKeys ?? []), feat] } },
  });
  expect(res.ok(), await res.text()).toBeTruthy();
}

/** The master's session page, on the card of the creature on turn (a tab of its own on a phone). */
export async function openNpcCard(m: Page, campaignId: string, label: string): Promise<Locator> {
  await openSessionPage(m, campaignId);
  await openTurn(m);
  const card = npcCardOf(m, label);
  await expect(card).toBeVisible();
  return card;
}

/** Passes the turn until `label` has it, and answers its card. */
export async function turnOfNpc(t: SpellsTable, label: string): Promise<Locator> {
  await passTurnsToAndWait(t.m, t.campaignId, label, t.m);
  const card = npcCardOf(t.m, label);
  await expect(card).toBeVisible();
  return card;
}

/** The Fanático casts `spellKey` over RPC, past whatever of the turn's economy is used, and the master's page reads it. */
export async function fanaticCastsRPC(t: SpellsTable, spellKey: string, level: number, target: string): Promise<void> {
  const enc = await getEncounterRPC(t.m, t.campaignId);
  const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
  const after = await combatRPC(t.m, 'CastSpell', {
    campaignId: t.campaignId,
    encounterId: enc.id,
    casterId: id('Fanático'),
    spellKey,
    slot: { level },
    targets: [{ combatantId: id(target) }],
    confirmedRules: ['MASTER_RULE_ACTION_USED', 'MASTER_RULE_BONUS_ACTION_USED', 'MASTER_RULE_BONUS_ACTION_SPELL_LIMIT'],
  });
  await waitForEncounterRevision(t.m, after);
}
