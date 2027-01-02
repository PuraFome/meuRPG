import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect, type Browser, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';
import { openSheetTab, endOpenSessionRPC, openSessionPage, openLive, startSessionRPC } from './live-session-support';
import { adjustVitalsRPC, attackCombatSquares, beginAttackCombatRPC, combatRPC, getEncounterRPC, passTurnsTo, passTurnsToAndWait, pensantusAttacks, tableForCombat, toren } from './combat-support';
import { tableForLevelUp, toren as levelUpToren } from './levelup-support';
import { castSheet, choiceCard } from './casting-support';
import { authStatePath, boxOf, callRPC, newSignedInContext, openActionTab, openCombatLog, openSpentGroup, viaTargetList } from './support';
import { thirdPlayer, type TrapTable } from './trap-support';
import { setDiceModeRPC } from './puzzles-support';
import { secondPlayer } from './theatre-support';
import { ATT_WIDTHS, attViewport, attunementScale, cropAtt, shootAtt } from './attunement-support';
import { brisa, brisaSheet } from './combat-support';
import { AXE_NAME, axeAndShieldTable, editAxe } from './two-handed-support';
import { featShotScale } from './feat-options-support';
import { createEntryRPC } from './content-support';
import { masterLog } from './combat-layout';
import { waitForEncounterRevision } from './revision-support';
import { expectScreenPasses, open, sizeOf } from './a11y-support';
import { goblinHits } from './players-page-support';

/** The gear (#562): the sheet's "Equipamento" with "Equipar" / "Guardar", and the combat's "Sacar ou guardar" with the cost of each change. */
async function scanGearScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport, ...featShotScale });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const gear = { weaponKeys: ['equipment:longsword', 'equipment:mace'], armorKey: 'equipment:chain-mail', shield: true, carriedKeys: ['equipment:mace'] };
    const table = await tableForCombat(m, p, `Acessibilidade trocas de arma ${Date.now()}`, true, true, { build: toren, sheet: gear });
    campaignId = table.campaignId;

    // The sheet: the two groups, then a shield stowed (the notice and the focus on the moved row).
    await openLive(p, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const equipment = p.getByRole('region', { name: 'Equipamento' });
    await expect(equipment.getByRole('heading', { name: 'Equipado', level: 3 })).toBeVisible();
    await expect(equipment.getByRole('heading', { name: 'Carregado', level: 3 })).toBeVisible();
    await expectScreenPasses(p, `Ficha, Equipamento ${where}`);
    await equipment.getByRole('button', { name: /^Guardar .*Escudo$/ }).click();
    await expect(equipment.getByRole('status')).toContainText('Guardado: Escudo.');
    await expect(equipment.getByRole('button', { name: /^Equipar .*Escudo$/ })).toBeFocused();
    await expectScreenPasses(p, `Ficha, Equipamento depois de guardar o escudo ${where}`);
    await equipment.getByRole('button', { name: /^Equipar .*Escudo$/ }).click();
    await expect(equipment.getByRole('button', { name: /^Guardar .*Escudo$/ })).toBeFocused();

    // The combat: the fold under the attacks on the player's turn, with what each change costs inside its button.
    await beginAttackCombatRPC(m, table, { Toren: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
    await openSessionPage(p, campaignId);
    const tab = await openActionTab(p, 'Ataques');
    await expect(tab.getByRole('button', { name: 'Sacar ou guardar' })).toBeVisible();
    await expect(tab.getByText('1ª arma do turno: grátis; depois, a ação. Escudo: ação. Armadura: só fora do combate.')).toBeVisible();
    await expect(tab.getByRole('button', { name: /^Guardar grátis Espada longa$/ })).toBeVisible();
    await expect(tab.getByRole('button', { name: /Cota de malha/ })).toHaveCount(0);
    await expectScreenPasses(p, `Combate, Sacar ou guardar ${where}`);
    await tab.getByRole('button', { name: /^Guardar grátis Espada longa$/ }).click();
    await expect(tab.getByRole('status').filter({ hasText: 'Guardado: Espada longa.' })).toBeVisible();
    await expect(tab.getByRole('button', { name: /^Sacar .* Espada longa$/ })).toBeFocused();
    // The free interaction is spent: the next change costs the action.
    await expect(tab.getByRole('button', { name: /^Sacar ação Maça$/ })).toBeVisible();
    await expectScreenPasses(p, `Combate, Sacar ou guardar, depois da interação gratuita ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

test('o equipamento passa no axe e nas conferências de layout no tema claro, no desktop', { tag: ['@a11y', '@562'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanGearScreens(browser, 'light', 1280);
});

test('o equipamento passa no axe e nas conferências de layout no tema escuro, no celular', { tag: ['@a11y', '@562'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanGearScreens(browser, 'dark', 390);
});

/**
 * A versatile weapon on the combat rail (#849, board 580-14): with the shield equipped the stats keep the one-handed dice and a second
 * line says what two hands need; with the shield stowed the stats show the two-handed dice and the second line says the one-handed ones. Pictures are saved when `E2E_SHOTS_DIR` names a folder.
 */
/** The fighter's Dueling style: its +2 needs the weapon in one hand. */
const duelingStyle = 'feature:fighter-fighting-style-dueling';

async function scanVersatileRail(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport, deviceScaleFactor: 2 });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport, deviceScaleFactor: 2 });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  const shotsDir = process.env.E2E_SHOTS_DIR;
  const shoot = async (at: Locator, name: string) => {
    if (shotsDir) {
      await at.scrollIntoViewIfNeeded();
      await at.screenshot({ path: `${shotsDir}/849-${name}-${width}-${colorScheme === 'light' ? 'claro' : 'escuro'}.png` });
    }
  };
  let campaignId = '';
  const begin = async (name: string, gear: Record<string, unknown>, at?: Record<string, [number, number]>) => {
    const table = await tableForCombat(m, p, `Acessibilidade empunhadura ${name} ${Date.now()}`, true, true, { build: toren, sheet: gear });
    campaignId = table.campaignId;
    await beginAttackCombatRPC(m, table, { Toren: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 }, at);
    await openSessionPage(p, campaignId);
    const tab = await openActionTab(p, 'Ataques');
    const row = tab.locator('app-action-row').filter({ has: p.getByRole('button', { name: 'Atacar com Espada longa' }) });
    return { tab, row, line: row.getByTestId('versatile-line'), stats: row.locator('.row__detail').first() };
  };
  const checkLayout = async (row: Locator, line: Locator) => {
    // The line wraps inside the row: it never makes the row wider than the screen, and it sits under the stats.
    const rowBox = await boxOf(row);
    const lineBox = await boxOf(line);
    expect(lineBox.x).toBeGreaterThanOrEqual(rowBox.x);
    expect(lineBox.x + lineBox.width).toBeLessThanOrEqual(rowBox.x + rowBox.width + 1);
    expect(rowBox.x + rowBox.width).toBeLessThanOrEqual(width);
    const stats = await boxOf(row.locator('.row__detail').first());
    expect(lineBox.y).toBeGreaterThanOrEqual(stats.y + stats.height - 1);
    expect(await p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  };
  try {
    await m.goto('/');
    await p.goto('/');

    // The shield is equipped: the one-handed dice on the stats, and what two hands need on the second line.
    const withShield = await begin('com escudo', { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', shield: true });
    await expect(withShield.stats).toContainText('1d8 + 3 cortante');
    await expect(withShield.line).toHaveText('Com duas mãos, sem o escudo: 1d10 + 3');
    await checkLayout(withShield.row, withShield.line);
    await expectScreenPasses(p, `Combate, espada longa com o escudo ${where}`);
    await shoot(withShield.row, 'trilho-com-escudo');

    // Stowing the shield in the combat (the action) asks the options again: the attack, now in the spent group, reads the new grip.
    const fold = withShield.tab.locator('app-fold').filter({ has: p.getByRole('heading', { name: 'Sacar ou guardar' }) });
    await fold.getByRole('button', { name: /^Guardar .*Escudo$/ }).click();
    const spent = await openSpentGroup(p, 'Ação');
    await expect(spent.getByTestId('versatile-line')).toHaveText('Com duas mãos; com uma: 1d8 + 3');
    await endOpenSessionRPC(m, campaignId);

    // The Dueling style keeps the lone sword in one hand: the one-handed dice with the +2, and the two-handed dice without it on the line.
    const dueling = await begin('Duelismo', { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', featureChoiceKeys: [duelingStyle] });
    await expect(dueling.stats).toContainText('1d8 + 5 cortante');
    await expect(dueling.line).toHaveText('Com duas mãos, sem o Duelismo: 1d10 + 3');
    await checkLayout(dueling.row, dueling.line);
    await expectScreenPasses(p, `Combate, espada longa sozinha com Duelismo ${where}`);
    await shoot(dueling.row, 'trilho-duelismo');
    await endOpenSessionRPC(m, campaignId);

    // The shield stowed before the combat: both hands, so the stats show the two-handed dice and the line the one-handed ones.
    const bothHands = await begin('duas mãos', { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', shield: true, carriedKeys: ['equipment:shield'] }, { ...attackCombatSquares, Toren: [10, 5] });
    await expect(bothHands.line).toHaveText('Com duas mãos; com uma: 1d8 + 3');
    await expect(bothHands.stats).toContainText('1d10 + 3 cortante');
    await checkLayout(bothHands.row, bothHands.line);
    await expectScreenPasses(p, `Combate, espada longa com as duas mãos ${where}`);
    await shoot(bothHands.row, 'trilho-duas-maos');

    // The attack the player picks from the rail rolls the dice the line shows.
    await p.getByRole('button', { name: 'Atacar com Espada longa' }).click();
    await viaTargetList(p, p.getByRole('dialog', { name: 'Atacar com Espada longa' }));
    await p.getByRole('radiogroup').getByText('Capitão Goblin', { exact: true }).click();
    await p.getByRole('button', { name: 'Digitar o resultado' }).click();
    await p.getByLabel(/Role 1d20/).fill('16');
    await p.getByRole('button', { name: 'Confirmar 16' }).click();
    await expect(p.getByText('Acertou').first()).toBeVisible();
    // The damage step asks for the dice of the grip: the two-handed 1d10, and the typed result is the server's roll.
    await p.getByRole('button', { name: 'Digitar o resultado' }).click();
    const typed = p.getByRole('dialog').locator('input:visible').last();
    await typed.fill('9');
    await p.getByRole('button', { name: 'Aplicar 12 de dano' }).click();
    await expect(p.getByRole('button', { name: 'Voltar à sua vez' })).toBeVisible();
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId).catch(() => undefined);
    }
    await master.close();
    await player.close();
  }
}

for (const [width, colorScheme] of [[390, 'light'], [768, 'dark'], [1280, 'light'], [390, 'dark'], [768, 'light'], [1280, 'dark']] as const) {
  test(`a linha de duas mãos da arma versátil no trilho de ações cabe e passa no axe, ${width}px, tema ${colorScheme === 'light' ? 'claro' : 'escuro'}`, { tag: ['@a11y', '@849'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await scanVersatileRail(browser, colorScheme, width);
  });
}

/**
 * A versatile weapon on the character sheet (#849, board 580-13): the attack row shows the dice of the grip in use and the
 * other grip in the rail's words, with the shield equipped and with it stowed. Pictures are saved when `E2E_SHOTS_DIR` names a folder.
 */
async function scanVersatileSheet(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport, deviceScaleFactor: 2 });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport, deviceScaleFactor: 2 });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  const shotsDir = process.env.E2E_SHOTS_DIR;
  const campaigns: string[] = [];
  const open = async (name: string, gear: Record<string, unknown>) => {
    const table = await tableForCombat(m, p, `Acessibilidade ficha empunhadura ${name} ${Date.now()}`, true, true, { build: toren, sheet: gear });
    campaigns.push(table.campaignId);
    await openLive(p, `/campaigns/${table.campaignId}/characters/${table.characterId}`);
    const attacks = p.getByRole('region', { name: 'Ataques' });
    const row = attacks.getByRole('row').filter({ hasText: 'Espada longa' });
    return { row, damage: row.locator('.attacks__damage'), line: row.getByTestId('versatile-line') };
  };
  const check = async (row: Locator, line: Locator, screen: string, shot: string) => {
    // The line wraps inside its cell, under the dice, and the page never scrolls sideways.
    const rowBox = await boxOf(row);
    const lineBox = await boxOf(line);
    expect(lineBox.x + lineBox.width).toBeLessThanOrEqual(rowBox.x + rowBox.width + 1);
    expect(rowBox.x + rowBox.width).toBeLessThanOrEqual(width);
    expect(await p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await expectScreenPasses(p, `${screen} ${where}`);
    if (shotsDir) {
      await row.scrollIntoViewIfNeeded();
      await row.screenshot({ path: `${shotsDir}/849-${shot}-${width}-${colorScheme === 'light' ? 'claro' : 'escuro'}.png` });
    }
  };
  try {
    await m.goto('/');
    await p.goto('/');

    const withShield = await open('com escudo', { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', shield: true });
    await expect(withShield.damage).toContainText('1d8 + 3 cortante');
    await expect(withShield.line).toHaveText('Com duas mãos, sem o escudo: 1d10 + 3');
    await check(withShield.row, withShield.line, 'Ficha, espada longa com o escudo', 'ficha-com-escudo');

    const bothHands = await open('duas mãos', { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', shield: true, carriedKeys: ['equipment:shield'] });
    await expect(bothHands.damage).toContainText('1d10 + 3 cortante');
    await expect(bothHands.line).toHaveText('Com duas mãos; com uma: 1d8 + 3');
    await check(bothHands.row, bothHands.line, 'Ficha, espada longa com as duas mãos', 'ficha-duas-maos');

    // The Dueling style keeps the lone sword in one hand: the one-handed dice with the +2 and its note, and the two-handed dice without it on the line.
    const dueling = await open('Duelismo', { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', featureChoiceKeys: [duelingStyle] });
    await expect(dueling.damage).toContainText('1d8 + 5 cortante');
    await expect(dueling.line).toHaveText('Com duas mãos, sem o Duelismo: 1d10 + 3');
    await expect(dueling.row).toContainText('Inclui +2 de Estilo de Luta: Duelismo (sem outra arma na mão)');
    await check(dueling.row, dueling.line, 'Ficha, espada longa sozinha com Duelismo', 'ficha-duelismo');
  } finally {
    for (const id of campaigns) {
      await endOpenSessionRPC(m, id).catch(() => undefined);
    }
    await master.close();
    await player.close();
  }
}

for (const [width, colorScheme] of [[390, 'light'], [768, 'dark'], [1280, 'light'], [390, 'dark'], [768, 'light'], [1280, 'dark']] as const) {
  test(`a linha de duas mãos da arma versátil na ficha cabe e passa no axe, ${width}px, tema ${colorScheme === 'light' ? 'claro' : 'escuro'}`, { tag: ['@a11y', '@849'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await scanVersatileSheet(browser, colorScheme, width);
  });
}

/** The attunement (#561): the sheet's "Itens mágicos" and "Sintonização" for the owner (window closed) and the master (open), the picker and "Remover item". */
async function scanAttunementScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const sheet = { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', magicItems: [{ key: 'item:ring-of-protection' }, { key: 'item:bag-of-holding' }] };
    const table = await tableForCombat(m, p, `Acessibilidade sintonização ${Date.now()}`, true, true, { build: toren, sheet });
    campaignId = table.campaignId;

    // The owner outside a rest: the list, the pills and "Muda num descanso".
    await openLive(p, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const equipment = p.getByRole('region', { name: 'Equipamento' });
    await expect(equipment.getByRole('heading', { name: /^Itens mágicos/, level: 3 })).toBeVisible();
    await expect(equipment.getByText('Muda num descanso')).toBeVisible();
    await expectScreenPasses(p, `Ficha, Itens mágicos ${where}`);

    // The picker and the removal, from the master's, since the owner's sheet is locked.
    await openLive(m, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const masterGear = m.getByRole('region', { name: 'Equipamento' });
    await masterGear.getByRole('button', { name: 'Adicionar item mágico' }).click();
    const picker = m.getByRole('dialog', { name: 'Adicionar item mágico' });
    await expect(picker.getByRole('button', { name: 'Adicionar item' })).toHaveAttribute('aria-disabled', 'true');
    await expectScreenPasses(m, `Adicionar item mágico ${where}`);
    await m.keyboard.press('Escape');
    await expect(picker).toBeHidden();
    await masterGear.getByRole('button', { name: /^Remover item · / }).first().click();
    const removal = m.getByRole('alertdialog', { name: /^Remover .*\?$/ });
    await expect(removal).toBeVisible();
    await expectScreenPasses(m, `Remover item ${where}`);
    await removal.getByRole('button', { name: 'Cancelar' }).click();
    await expect(removal).toBeHidden();

    // The master attunes at any time.
    await m.getByRole('button', { name: 'Mudar sintonização' }).click();
    const att = m.getByRole('dialog', { name: /^Sintonização/ });
    await expect(att).toBeVisible();
    await expectScreenPasses(m, `Sintonização, o mestre ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

/** Saves the viewport as `<issue>-<screen slug>-<width>-<scheme>.png` in `dir`. */
async function saveViewportShot(page: Page, dir: string, issue: string, screen: string): Promise<void> {
  const width = page.viewportSize()?.width ?? 0;
  const dark = await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches);
  const slug = screen
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')
    .slice(0, 70);
  await page.screenshot({ path: join(dir, `${issue}-${slug}-${width}-${dark ? 'dark' : 'light'}.png`) });
}

/** Judges a screen of the charges and the ammunition like every other and, when `E2E_SHOTS_DIR` names a folder, saves its viewport as `563-<screen>-<width>-<scheme>.png`. */
async function expectChargesScreen(page: Page, screen: string): Promise<void> {
  await expectScreenPasses(page, screen);
  const dir = process.env.E2E_SHOTS_DIR;
  if (!dir) {
    return;
  }
  mkdirSync(dir, { recursive: true });
  // A sheet page opens on its header: bring the equipment section to the top so the shot shows the rows, unless a dialog is open over the page.
  const gear = page.getByRole('region', { name: 'Equipamento' });
  if ((await page.locator('[role="dialog"]:visible, [role="alertdialog"]:visible').count()) === 0 && (await gear.count()) > 0) {
    await gear.first().evaluate((el) => el.scrollIntoView({ block: 'start' }));
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  }
  await saveViewportShot(page, dir, '563', screen);
}

/**
 * The charges of magic items and the ammunition (#563), through the real stack: the owner's locked sheet with its item rows
 * (normal, at 0, destroyed, a ring that never recharges, an item with no charge data), the use sheet, the d20 of the last
 * charge and the row that asks for it, then the ammunition list (empty with the free-text hint, "Adicionar munição", with a
 * kind and nothing to recover). A rolled start that waits for the master needs no extra step: the sword is in the sheet. The
 * recovery after a shot needs a combat: its other states are in the unit specs of the panel.
 */
async function scanChargesScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const sheet = {
      weaponKeys: ['equipment:longsword', 'equipment:longbow'],
      armorKey: 'equipment:chain-mail',
      equipment: [{ name: 'Mochila', quantity: 1 }, { name: 'Flechas (20)', quantity: 1 }],
      magicItems: [
        { key: 'item:ring-of-shooting-stars' },
        { key: 'item:staff-of-fire' },
        { key: 'item:luck-blade' },
        { key: 'item:ring-of-evasion' },
        { key: 'item:scarab-of-protection' },
        { key: 'item:ring-of-three-wishes' },
        { key: 'item:ring-of-protection' },
      ],
    };
    const table = await tableForCombat(m, p, `Acessibilidade cargas ${Date.now()}`, true, true, { build: toren, sheet });
    campaignId = table.campaignId;
    const route = `/campaigns/${campaignId}/characters/${table.characterId}`;

    // The master puts the items in the states of the board: the evasion ring at 0, the scarab destroyed, the staff at its last charge.
    const read = await callRPC(m, 'meurpg.characters.v1.CharacterService/GetCharacter', { campaignId, characterId: table.characterId });
    expect(read.ok(), await read.text()).toBeTruthy();
    const entries = ((await read.json()).character.sheet.full.magicItems ?? []) as { id: string; key: string }[];
    const entryOf = (key: string) => entries.find((e) => e.key === key)!.id;
    const setCharges = async (key: string, chargesLeft: number, lost = 'ITEM_LOSS_UNSPECIFIED') => {
      const res = await callRPC(m, 'meurpg.play.v1.ChargesService/SetCharges', {
        campaignId,
        characterId: table.characterId,
        entryId: entryOf(key),
        chargesLeft,
        lost,
        idempotencyKey: crypto.randomUUID(),
      });
      expect(res.ok(), await res.text()).toBeTruthy();
    };
    await setCharges('item:ring-of-shooting-stars', 5);
    await setCharges('item:ring-of-evasion', 0);
    await setCharges('item:scarab-of-protection', 0, 'ITEM_LOSS_GONE');
    await setCharges('item:staff-of-fire', 1);

    // The owner's locked sheet: "Usar" works, the rest only the master changes.
    await openLive(p, route);
    const gear = p.getByRole('region', { name: 'Equipamento' });
    const rowOf = (name: RegExp) => gear.locator('.magic-row').filter({ hasText: name });
    await expect(rowOf(/Anel de estrelas cadentes/).getByText('5 de 6 cargas')).toBeVisible();
    if (width === 390) {
      // The count and its word are one unit: on a phone the six pips take the line, and "5 de 6 cargas" moves under them whole.
      const lineTops = await rowOf(/Anel de estrelas cadentes/)
        .getByText('5 de 6 cargas')
        .evaluate((el) => {
          const tops = new Set<number>();
          const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
          for (let node = walker.nextNode(); node; node = walker.nextNode()) {
            if (!node.textContent?.trim()) {
              continue;
            }
            const range = document.createRange();
            range.selectNodeContents(node);
            for (const rect of Array.from(range.getClientRects())) {
              tops.add(Math.round(rect.top));
            }
          }
          return tops.size;
        });
      expect(lineTops, 'the charge count and "cargas" share one line').toBe(1);
    }
    await expect(rowOf(/Anel de estrelas cadentes/).getByText('Volta 1d6 ao amanhecer')).toBeVisible();
    await expect(gear.getByText('Travada: usar cargas continua valendo, o resto, só o mestre muda.')).toBeVisible();
    await expect(rowOf(/Anel de evasão/).getByRole('button', { name: /^Usar / })).toHaveAttribute('aria-disabled', 'true');
    await expect(rowOf(/Escaravelho/).getByText('Destruída')).toBeVisible();
    await expect(rowOf(/Anel de proteção/).getByText('Pede sintonização')).toBeVisible();
    await expectChargesScreen(p, `Ficha, itens com cargas ${where}`);

    // The use sheet.
    await rowOf(/Anel de estrelas cadentes/).getByRole('button', { name: /^Usar / }).click();
    const use = p.getByRole('dialog', { name: /^Usar / });
    await expect(use.getByText('Restam 5 de 6 cargas')).toBeVisible();
    await expectChargesScreen(p, `Usar cargas ${where}`);
    await use.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(use).toBeHidden();
    // The focus goes back to the item's "Usar".
    await expect(rowOf(/Anel de estrelas cadentes/).getByRole('button', { name: /^Usar / })).toBeFocused();

    // The last charge of a staff that rolls a d20: the alert, then the row that asks for the roll.
    await rowOf(/Cajado do fogo/).getByRole('button', { name: /^Usar / }).click();
    await p.getByRole('dialog', { name: /^Usar / }).getByRole('button', { name: /^Gastar 1 carga/ }).click();
    const last = p.getByRole('alertdialog', { name: 'A última carga se foi' });
    await expect(last).toBeVisible();
    await expectChargesScreen(p, `A última carga se foi ${where}`);
    // Esc and the close button both close it, and neither skips the die; the backdrop does not. The focus goes back to the row.
    if (colorScheme === 'dark') {
      await p.keyboard.press('Escape');
    } else {
      await last.getByRole('button', { name: 'Fechar' }).first().click();
    }
    await expect(last).toBeHidden();
    await expect(rowOf(/Cajado do fogo/).getByRole('button', { name: /^Rolar/ })).toBeFocused();
    await expect(rowOf(/Cajado do fogo/).getByText('Falta rolar o d20 da última carga.')).toBeVisible();
    await expect(rowOf(/Cajado do fogo/).getByRole('button', { name: /^Rolar/ })).toBeVisible();
    await expectChargesScreen(p, `Ficha, o d20 da última carga espera ${where}`);

    // The ammunition: no kind counted, the free text looks like ammunition.
    await expect(gear.getByText('“Flechas (20)” parece munição: para o app contar, adicione em Munição.')).toBeVisible();
    await expectChargesScreen(p, `Ficha, munição vazia com a dica ${where}`);

    // The master adds a kind; the list shows, with nothing to recover yet.
    await openLive(m, route);
    const masterGear = m.getByRole('region', { name: 'Equipamento' });
    await masterGear.getByRole('button', { name: 'Adicionar', exact: true }).click();
    const add = m.getByRole('dialog', { name: 'Adicionar munição' });
    await expect(add).toBeVisible();
    await expectChargesScreen(m, `Adicionar munição ${where}`);
    await add.getByRole('button', { name: /^Adicionar 20 flechas/ }).click();
    await expect(add).toBeHidden();
    await expect(masterGear.getByRole('heading', { name: 'Munição contada pelo app' })).toBeVisible();
    await expect(masterGear.getByRole('button', { name: 'Recuperar a metade' })).toHaveAttribute('aria-disabled', 'true');
    await expect(masterGear.getByText('Nada gasto no último combate: não há o que recuperar.')).toBeVisible();
    await expectChargesScreen(m, `Ficha, munição contada, nada a recuperar ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`os itens com cargas e a munição passam no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro, no desktop' : 'escuro, no celular'}`, { tag: ['@a11y', '@563'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanChargesScreens(browser, colorScheme, width);
  });
}

/** A level 5 tiefling fighter (no spells of its own): the sheet shows only what the Infernal Legacy grants. Charisma 14 (+2 from the race). */
const infernalFighter = { ...levelUpToren, name: 'Asmodea', raceKey: 'race:tiefling', race: 'Tiefling', level: 5, scores: { for: 16, des: 12, con: 15, int: 10, sab: 12, car: 14 } };

/** The "Recursos" box and "Magias concedidas" of the Infernal Legacy on the player's sheet, with the Darkness and Hellish Rebuke uses spent or whole. */
async function expectInfernalSheet(p: Page, darknessSpent: boolean, rebukeSpent = false): Promise<void> {
  const resources = p.getByRole('region', { name: 'Recursos' });
  const rebukeUse = resources.getByRole('listitem').filter({ hasText: 'Legado Infernal: Repreensão Infernal' });
  const darknessUse = resources.getByRole('listitem').filter({ hasText: 'Legado Infernal: Escuridão' });
  await expect(rebukeUse).toContainText(rebukeSpent ? '0 de 1' : '1 de 1');
  await expect(rebukeUse).toContainText('Volta num descanso longo');
  await expect(darknessUse).toContainText(darknessSpent ? '0 de 1' : '1 de 1');
  await expect(darknessUse).toContainText('Volta num descanso longo');
  const granted = p.getByRole('region', { name: 'Magias concedidas' });
  const rowOf = (spell: string) => granted.getByRole('listitem').filter({ hasText: spell });
  await expect(rowOf('Taumaturgia').getByText('À vontade', { exact: true })).toBeVisible();
  await expect(rowOf('Repreensão Infernal').getByText('Gasta um uso de Legado Infernal: Repreensão Infernal', { exact: true })).toBeVisible();
  await expect(rowOf('Escuridão').getByText('Gasta um uso de Legado Infernal: Escuridão', { exact: true })).toBeVisible();
}

/** Opens "Conjurar fora do combate" on the player's sheet of the session and waits for the list of spells. */
async function openInfernalCastList(p: Page): Promise<Locator> {
  await openSheetTab(p);
  await p.getByRole('button', { name: 'Conjurar fora do combate', exact: true }).click();
  const sheet = castSheet(p);
  await expect(sheet.getByText('Magia', { exact: true }).first()).toBeVisible();
  return sheet;
}

/** Scrolls `region` to the top of the viewport, just below the app's sticky header, and waits for the page to settle. */
async function scrollBelowHeader(page: Page, region: Locator): Promise<void> {
  await region.evaluate((el) => el.scrollIntoView({ block: 'start' }));
  const header = await page.locator('header.app-bar').evaluate((el) => el.getBoundingClientRect().height);
  await page.evaluate((by) => window.scrollBy(0, -by), header);
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
}

/**
 * Judges a state of the Infernal Legacy (#966) like every other and, when `E2E_SHOTS_DIR` names a folder, saves its viewport as
 * `966-<screen>-<width>-<scheme>.png`, with `region` (the sheet's "Recursos" box) just below the sticky header; at 390px it saves
 * a second shot with "Magias concedidas" there, so the Darkness row is seen.
 */
async function expectInfernalScreen(page: Page, screen: string, region?: Locator): Promise<void> {
  await expectScreenPasses(page, screen);
  const dir = process.env.E2E_SHOTS_DIR;
  if (!dir) {
    return;
  }
  mkdirSync(dir, { recursive: true });
  if (region) {
    await scrollBelowHeader(page, region);
  }
  await saveViewportShot(page, dir, '966', screen);
  if (region && (page.viewportSize()?.width ?? 0) <= 390) {
    await scrollBelowHeader(page, page.getByRole('region', { name: 'Magias concedidas' }));
    await saveViewportShot(page, dir, '966', `${screen}, Magias concedidas`);
  }
}

/** Picks a spell of the cast sheet's list, shows the way card of its grant with the uses text, and goes back to the list. */
async function expectInfernalWay(p: Page, sheet: Locator, spell: string, uses: string, screen: string): Promise<void> {
  await choiceCard(sheet, spell).click();
  await expect(sheet.locator('.frame__title')).toHaveText(spell);
  await expect(choiceCard(sheet, 'Legado Infernal')).toContainText(uses);
  await expectInfernalScreen(p, screen);
  await sheet.getByRole('button', { name: 'Outra magia' }).click();
  await expect(sheet.getByText('Magia', { exact: true }).first()).toBeVisible();
}

/**
 * The Infernal Legacy of a tiefling (#966), through the real stack: the sheet's "Recursos" box with one row for each use and
 * "Magias concedidas" with the three spells, then the same with the Darkness use spent, then the cast sheet outside a combat:
 * the list (Darkness off with its reason: its use was spent and a fighter has no slot to cast it with) and the way card of Thaumaturgy and of
 * Hellish Rebuke ("À vontade", "1 uso restante"). The Darkness way card ("sem usos") cannot be reached: a spell with no way
 * that works is off in the list. Last, the sheet with both uses spent (Hellish Rebuke and Darkness: "0 de 1" each).
 */
async function scanInfernalLegacyScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: width <= 390 ? 700 : 900 };
  const master = await newSignedInContext(browser, 'Mestre Teste', { colorScheme, viewport });
  const player = await newSignedInContext(browser, 'Jogador Teste', { colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForLevelUp(m, p, `Acessibilidade legado infernal ${Date.now()}`, { build: infernalFighter, milestone: false });
    campaignId = table.campaignId;
    const route = `/campaigns/${campaignId}/characters/${table.characterId}`;

    await open(p, route);
    await expectInfernalSheet(p, false);
    await expectInfernalScreen(p, `Ficha, o Legado Infernal inteiro ${where}`, p.getByRole('region', { name: 'Recursos' }));

    await adjustVitalsRPC(m, campaignId, table.characterId, { resourcesUsed: [{ key: 'infernal_legacy_darkness', used: 1 }] });
    await open(p, route);
    await expectInfernalSheet(p, true);
    await expectInfernalScreen(p, `Ficha, o Legado Infernal com a Escuridão gasta ${where}`, p.getByRole('region', { name: 'Recursos' }));

    await openSessionPage(p, campaignId);
    const sheet = await openInfernalCastList(p);
    await expect(sheet.getByRole('radio', { name: /^Taumaturgia/ })).toBeEnabled();
    await expect(sheet.getByRole('radio', { name: /^Repreensão Infernal/ })).toBeEnabled();
    await expect(sheet.getByRole('radio', { name: /^Escuridão/ })).toBeDisabled();
    await expect(sheet.getByText('Sem espaço de magia nem usos livres.')).toBeVisible();
    await expectInfernalScreen(p, `Conjurar fora do combate, as magias do Legado Infernal ${where}`);
    await expectInfernalWay(p, sheet, 'Taumaturgia', 'À vontade', `Conjurar Taumaturgia pelo Legado Infernal ${where}`);
    await expectInfernalWay(p, sheet, 'Repreensão Infernal', '1 uso restante', `Conjurar Repreensão Infernal pelo Legado Infernal ${where}`);

    await adjustVitalsRPC(m, campaignId, table.characterId, { resourcesUsed: [{ key: 'infernal_legacy_hellish_rebuke', used: 1 }] });
    await open(p, route);
    await expectInfernalSheet(p, true, true);
    await expectInfernalScreen(p, `Ficha, o Legado Infernal todo gasto ${where}`, p.getByRole('region', { name: 'Recursos' }));
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`a11y: as linhas do Legado Infernal e as entradas de conjuração passam no axe e no layout no tema ${colorScheme} a ${width}px`, { tag: ['@a11y', '@966'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await scanInfernalLegacyScreens(browser, colorScheme, width);
  });
}

/**
 * The ammunition on the attack row (#563), through the real stack: the bow with no kind counted (no tag), counted with 7 (a tag),
 * at 3 (warning), at 0 (dashed tag, "Atacar" off with the reason) and the improvised melee row, which stays open and never carries
 * a count. The master sets the count, the player's screen re-reads the turn. The two bow buttons are named in full: a bow has two rows.
 */
async function scanAmmunitionAttackScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const table = await tableForCombat(m, p, `Acessibilidade munição no ataque ${Date.now()}`, true, true, {
      sheet: { ...pensantusAttacks, weaponKeys: ['equipment:dagger', 'equipment:longbow'] },
    });
    campaignId = table.campaignId;
    await beginAttackCombatRPC(m, table, { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
    const setArrows = async (quantity: number) => {
      const res = await callRPC(m, 'meurpg.play.v1.ChargesService/SetAmmunition', { campaignId, characterId: table.characterId, ammoKey: 'equipment:arrow', quantity });
      expect(res.ok(), await res.text()).toBeTruthy();
    };
    const bow = p.getByRole('button', { name: 'Atacar com Arco longo', exact: true });
    const melee = p.getByRole('button', { name: 'Atacar com Arco longo, corpo a corpo', exact: true });
    const tag = p.getByTestId('ammo-tag');
    const reread = async () => {
      await openSessionPage(p, campaignId);
      await openActionTab(p, 'Ataques');
    };

    // No kind counted: the shot goes, no tag; the melee line is its own row, with its note.
    await reread();
    await expect(bow).toBeVisible();
    await expect(tag).toHaveCount(0);
    await expect(bow).not.toHaveAttribute('aria-disabled', 'true');
    await expect(melee).toBeVisible();
    await expect(p.getByText('Improvisado: não gasta flecha.')).toBeVisible();
    await expectChargesScreen(p, `Ataques, arco sem munição contada e a linha corpo a corpo ${where}`);

    await setArrows(7);
    await reread();
    await expect(tag).toHaveText('7 flechas');
    await expect(bow).not.toHaveAttribute('aria-disabled', 'true');
    await expectChargesScreen(p, `Ataques, 7 flechas ${where}`);

    await setArrows(3);
    await reread();
    await expect(tag).toContainText('3 flechas');
    await expect(bow).not.toHaveAttribute('aria-disabled', 'true');
    await expectChargesScreen(p, `Ataques, 3 flechas em aviso ${where}`);

    await setArrows(0);
    await reread();
    await expect(tag).toHaveText('0 flechas');
    await expect(bow).toHaveAttribute('aria-disabled', 'true');
    await expect(p.getByText('Sem flechas: o tiro não sai.')).toBeVisible();
    await expect(bow).toHaveAccessibleDescription('Sem flechas: o tiro não sai.');
    await expect(melee).not.toHaveAttribute('aria-disabled', 'true');
    await expect(tag).toHaveCount(1);
    await expectChargesScreen(p, `Ataques, sem flechas e a linha corpo a corpo aberta ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`a munição na linha de ataque passa no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro, no desktop' : 'escuro, no celular'}`, { tag: ['@a11y', '@563'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanAmmunitionAttackScreens(browser, colorScheme, width);
  });
}

/**
 * The log of charges and ammunition (#563), through the real stack: a shot with the bow, the last charge of a staff that rolls a
 * d20 and the d20 that left it with no charges. The master and the owner read the three lines; they are the same axe states of the
 * log as the others. The player acts through the RPCs of the owner (a shot, a use, a roll), the screens only read.
 */
async function scanChargesLogScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const table = await tableForCombat(m, p, `Acessibilidade registro de cargas ${Date.now()}`, true, true, {
      sheet: { ...pensantusAttacks, weaponKeys: ['equipment:dagger', 'equipment:longbow'], magicItems: [{ key: 'item:staff-of-fire' }] },
    });
    campaignId = table.campaignId;
    const enc = await beginAttackCombatRPC(m, table, { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
    const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
    const ok = async (res: Awaited<ReturnType<typeof callRPC>>) => expect(res.ok(), await res.text()).toBeTruthy();

    // Seven arrows counted and the staff at its last charge, as the master sets them.
    await ok(await callRPC(m, 'meurpg.play.v1.ChargesService/SetAmmunition', { campaignId, characterId: table.characterId, ammoKey: 'equipment:arrow', quantity: 7 }));
    const read = await callRPC(m, 'meurpg.characters.v1.CharacterService/GetCharacter', { campaignId, characterId: table.characterId });
    expect(read.ok(), await read.text()).toBeTruthy();
    const entries = ((await read.json()).character.sheet.full.magicItems ?? []) as { id: string; key: string }[];
    const staff = entries.find((e) => e.key === 'item:staff-of-fire')!.id;
    await ok(await callRPC(m, 'meurpg.play.v1.ChargesService/SetCharges', { campaignId, characterId: table.characterId, entryId: staff, chargesLeft: 1, lost: 'ITEM_LOSS_UNSPECIFIED', idempotencyKey: crypto.randomUUID() }));

    // The owner shoots, spends the last charge and rolls the d20 (a 14: the staff stays, with no charges).
    await ok(await callRPC(p, 'meurpg.play.v1.CombatService/RollAttack', { campaignId, encounterId: enc.id, attackerId: id('Pensantus'), attackKey: 'equipment:longbow', targetId: id('Goblin 1'), idempotencyKey: crypto.randomUUID(), d20Face: 12 }));
    await ok(await callRPC(p, 'meurpg.play.v1.ChargesService/SpendCharges', { campaignId, characterId: table.characterId, entryId: staff, amount: 1, idempotencyKey: crypto.randomUUID() }));
    await ok(await callRPC(p, 'meurpg.play.v1.ChargesService/RollLastCharge', { campaignId, characterId: table.characterId, entryId: staff, idempotencyKey: crypto.randomUUID(), d20Face: 14 }));

    const lines = ['atirou com o Arco longo: 1 flecha, restam 6', 'gastou a última carga do Cajado do fogo', 'rolou 14 no d20 da última carga: o Cajado do fogo fica, sem cargas'];
    await openSessionPage(m, campaignId);
    const mlog = await masterLog(m);
    for (const line of lines) {
      await expect(mlog).toContainText(line);
    }
    await expectChargesScreen(m, `Registro do combate, cargas e munição, visto pelo mestre ${where}`);

    await openSessionPage(p, campaignId);
    const ownerLog = await openCombatLog(p);
    for (const line of lines) {
      await expect(ownerLog).toContainText(line);
    }
    await expectChargesScreen(p, `Registro do combate, cargas e munição, visto pelo dono ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`o registro de cargas e munição passa no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro, no desktop' : 'escuro, no celular'}`, { tag: ['@a11y', '@563'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanChargesLogScreens(browser, colorScheme, width);
  });
}

/**
 * The master's "Cargas e munição" in the Grupo tab (#563), through the real stack: the panel with an item at 0, a destroyed
 * one, a ring that never recharges and a kind of ammunition, the "Corrigir" stepper ("eram N"), the "Destruída" switch, the
 * ammunition's own stepper, then the long rest's "Amanhecer" row (on, off, and the explanation opened by the info button) and,
 * last, the panel's "Amanhecer" with its result. The server's refusals and the empty list are in the unit specs of the panel.
 */
async function scanChargesMasterScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: width <= 390 ? 700 : 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  m.setDefaultTimeout(20_000);
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const sheet = {
      weaponKeys: ['equipment:longbow'],
      armorKey: 'equipment:chain-mail',
      magicItems: [
        { key: 'item:ring-of-shooting-stars' },
        { key: 'item:ring-of-evasion' },
        { key: 'item:scarab-of-protection' },
        { key: 'item:ring-of-three-wishes' },
      ],
    };
    const table = await tableForCombat(m, p, `Acessibilidade cargas do grupo ${Date.now()}`, true, true, { build: toren, sheet });
    campaignId = table.campaignId;

    // The states of the board: the stars ring at 4, the evasion ring at 0, the scarab destroyed, 15 arrows counted.
    const read = await callRPC(m, 'meurpg.characters.v1.CharacterService/GetCharacter', { campaignId, characterId: table.characterId });
    expect(read.ok(), await read.text()).toBeTruthy();
    const entries = ((await read.json()).character.sheet.full.magicItems ?? []) as { id: string; key: string }[];
    const setCharges = async (key: string, chargesLeft: number, lost = 'ITEM_LOSS_UNSPECIFIED') => {
      const res = await callRPC(m, 'meurpg.play.v1.ChargesService/SetCharges', {
        campaignId,
        characterId: table.characterId,
        entryId: entries.find((e) => e.key === key)!.id,
        chargesLeft,
        lost,
        idempotencyKey: crypto.randomUUID(),
      });
      expect(res.ok(), await res.text()).toBeTruthy();
    };
    await setCharges('item:ring-of-shooting-stars', 4);
    await setCharges('item:ring-of-evasion', 0);
    await setCharges('item:scarab-of-protection', 0, 'ITEM_LOSS_GONE');
    const ammo = await callRPC(m, 'meurpg.play.v1.ChargesService/SetAmmunition', {
      campaignId,
      characterId: table.characterId,
      ammoKey: 'equipment:arrow',
      quantity: 15,
    });
    expect(ammo.ok(), await ammo.text()).toBeTruthy();

    await openSessionPage(m, campaignId, 'grupo');
    const panel = m.getByRole('region', { name: 'Cargas e munição' });
    await expect(panel.locator('.pc__name').filter({ hasText: 'Anel de estrelas cadentes' })).toBeVisible();
    await expect(panel.getByText('4 de 6')).toBeVisible();
    await expect(panel.getByText('Destruída')).toBeVisible();
    await expect(panel.locator('.pc__name').filter({ hasText: 'Flecha' })).toBeVisible();
    await expectChargesScreen(m, `Cargas e munição, o painel do mestre ${where}`);

    // "Corrigir" on an item: the stepper says what it was; a step and "Salvar".
    await panel.getByRole('button', { name: /^Corrigir Anel de estrelas cadentes/ }).click();
    const editor = panel.getByRole('group', { name: 'Corrigir Anel de estrelas cadentes' });
    await expect(editor).toContainText('eram 4');
    await expectChargesScreen(m, `Cargas e munição, corrigir um item ${where}`);
    await editor.getByRole('button', { name: /^Mais uma carga/ }).click();
    await editor.getByRole('switch', { name: 'Destruída' }).click();
    await expect(editor.getByRole('switch', { name: 'Destruída' })).toHaveAttribute('aria-checked', 'true');
    await expectChargesScreen(m, `Cargas e munição, "Destruída" ligada ${where}`);
    // "Destruída" zeroes the count and turning it off leaves it at 0: one step up, then the save.
    await editor.getByRole('switch', { name: 'Destruída' }).click();
    await editor.getByRole('button', { name: /^Mais uma carga/ }).click();
    await editor.getByRole('button', { name: 'Salvar' }).click();
    await expect(editor).toBeHidden();
    await expect(panel.getByText('1 de 6')).toBeVisible();
    await expectChargesScreen(m, `Cargas e munição, depois de corrigir ${where}`);

    // The ammunition has its own stepper, without the switch.
    await panel.getByRole('button', { name: 'Corrigir Flecha', exact: true }).click();
    const ammoEditor = panel.getByRole('group', { name: 'Corrigir Flecha' });
    await expect(ammoEditor).toContainText('eram 15');
    await expect(ammoEditor.getByRole('switch')).toHaveCount(0);
    await expectChargesScreen(m, `Cargas e munição, corrigir a munição ${where}`);
    await ammoEditor.getByRole('button', { name: 'Cancelar' }).click();
    await expect(ammoEditor).toBeHidden();

    // The long rest asks the dawn: on, off, and the explanation opened by the icon button.
    const rest = m.getByRole('region', { name: 'Descanso' });
    await rest.getByRole('button', { name: 'Descanso longo' }).click();
    const question = rest.getByRole('alertdialog', { name: 'Começar o descanso longo?' });
    const dawn = question.getByRole('checkbox', { name: 'Amanhecer' });
    await expect(dawn).toBeChecked();
    await expect(question.getByText('Anel de evasão: ', { exact: false })).toBeVisible();
    await expectChargesScreen(m, `Descanso longo, com o Amanhecer ${where}`);
    await dawn.click();
    await expect(question.getByText('As cargas do amanhecer ficam como estão:', { exact: false })).toBeVisible();
    await expectChargesScreen(m, `Descanso longo, Amanhecer desmarcado ${where}`);
    const info = question.getByRole('button', { name: 'O que é o Amanhecer' });
    await expect(info).toHaveAttribute('aria-expanded', 'false');
    await info.click();
    await expect(info).toHaveAttribute('aria-expanded', 'true');
    await expect(question.getByText('os itens que dizem “ao amanhecer” recebem as cargas de volta', { exact: false })).toBeVisible();
    await expectChargesScreen(m, `Descanso longo, a explicação do Amanhecer ${where}`);
    await rest.getByRole('button', { name: 'Cancelar' }).click();
    await expect(rest.getByRole('alertdialog')).toHaveCount(0);

    // The panel's "Amanhecer": the table's dawn, with what each item got back.
    await panel.getByRole('button', { name: 'Amanhecer' }).click();
    await expect(panel.getByText('Amanhecer. 2 itens receberam cargas:')).toBeVisible();
    await expectChargesScreen(m, `Cargas e munição, o Amanhecer feito ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`as cargas e a munição do grupo passam no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro, no desktop' : 'escuro, no celular'}`, { tag: ['@a11y', '@563'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanChargesMasterScreens(browser, colorScheme, width);
  });
}

/**
 * The states of the charges that the other scans of #563 leave out, through the real stack. The owner's sheet at a table that lets
 * each player choose, with the player's choice on physical dice: the use sheet loading ("Gastando...") and failing, a refusal of
 * the server in words (the master took charges away while the sheet was open), the d20 of the last charge with "Face do d20" first
 * and "Rolar no app" beside it, the result "Tirou 14", the 1 that leaves "Sem magia" ("Virou um cajado comum."), the 20 that asks
 * for the face of the regain die, and the item the master marked as keeping only its bonus ("Ficou só o +2 no ataque e no dano.").
 * Not reached here: a table that forces the app or the physical dice (the unit specs of the sheet), and the d20 rolled in the app
 * (the face is the server's, so the text of the result is not fixed).
 */
async function scanChargesRollScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  m.setDefaultTimeout(20_000);
  p.setDefaultTimeout(20_000);
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const sheet = {
      weaponKeys: ['equipment:longsword'],
      armorKey: 'equipment:chain-mail',
      magicItems: [
        { key: 'item:ring-of-shooting-stars' },
        { key: 'item:staff-of-fire' },
        { key: 'item:staff-of-striking' },
        { key: 'item:staff-of-the-magi' },
        { key: 'item:staff-of-power' },
      ],
    };
    const table = await tableForCombat(m, p, `Acessibilidade último d20 ${Date.now()}`, true, true, { build: toren, sheet });
    campaignId = table.campaignId;
    const route = `/campaigns/${campaignId}/characters/${table.characterId}`;
    await setDiceModeRPC(m, campaignId, 'DICE_MODE_PLAYERS_CHOOSE');
    const pref = await callRPC(p, 'meurpg.campaigns.v1.CampaignService/SetMyDicePreference', { campaignId, preference: 'DICE_PREFERENCE_PHYSICAL' });
    expect(pref.ok(), await pref.text()).toBeTruthy();

    const read = await callRPC(m, 'meurpg.characters.v1.CharacterService/GetCharacter', { campaignId, characterId: table.characterId });
    expect(read.ok(), await read.text()).toBeTruthy();
    const entries = ((await read.json()).character.sheet.full.magicItems ?? []) as { id: string; key: string }[];
    const setCharges = async (key: string, chargesLeft: number, lost = 'ITEM_LOSS_UNSPECIFIED') => {
      const res = await callRPC(m, 'meurpg.play.v1.ChargesService/SetCharges', {
        campaignId,
        characterId: table.characterId,
        entryId: entries.find((e) => e.key === key)!.id,
        chargesLeft,
        lost,
        idempotencyKey: crypto.randomUUID(),
      });
      expect(res.ok(), await res.text()).toBeTruthy();
    };
    await setCharges('item:staff-of-fire', 1);
    await setCharges('item:staff-of-striking', 1);
    await setCharges('item:staff-of-the-magi', 1);
    await setCharges('item:staff-of-power', 0, 'ITEM_LOSS_PARTLY_MAGIC');

    await openLive(p, route);
    const gear = p.getByRole('region', { name: 'Equipamento' });
    const rowOf = (name: RegExp) => gear.locator('.magic-row').filter({ hasText: name });
    const use = p.getByRole('dialog', { name: /^Usar / });
    const last = p.getByRole('alertdialog', { name: 'A última carga se foi' });
    const spend = '**/meurpg.play.v1.ChargesService/SpendCharges';

    // The use sheet while the server has not answered, then when it did not get through: the same sheet, with the reason.
    await rowOf(/Anel de estrelas cadentes/).getByRole('button', { name: /^Usar / }).click();
    await expect(use).toBeVisible();
    let answer!: () => void;
    const gate = new Promise<void>((resolve) => {
      answer = resolve;
    });
    await p.route(spend, async (r) => {
      await gate;
      await r.fulfill({ status: 503, contentType: 'application/json', body: '{"code":"unavailable","message":"x"}' });
    });
    await use.getByRole('button', { name: /^Gastar 1 carga/ }).click();
    await expect(use.getByRole('button', { name: 'Gastando...' })).toBeVisible();
    await expectChargesScreen(p, `Usar cargas, gastando ${where}`);
    answer();
    await expect(use.getByRole('alert')).toContainText('Nada mudou');
    await expectChargesScreen(p, `Usar cargas, o servidor não respondeu ${where}`);
    await p.unroute(spend);

    // The master takes the charges away while the sheet is open: the owner asks for three and the server says why not.
    await setCharges('item:ring-of-shooting-stars', 1);
    await use.getByRole('button', { name: 'Mais uma carga' }).click();
    await use.getByRole('button', { name: 'Mais uma carga' }).click();
    await use.getByRole('button', { name: /^Gastar 3 cargas/ }).click();
    await expect(use.getByRole('alert')).toContainText('Cargas a menos');
    await expectChargesScreen(p, `Usar cargas, o servidor recusou ${where}`);
    await use.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(use).toBeHidden();

    // The d20 with the player's own dice: "Face do d20" leads, "Rolar no app" stays beside it.
    await rowOf(/Cajado do fogo/).getByRole('button', { name: /^Usar / }).click();
    await use.getByRole('button', { name: /^Gastar 1 carga/ }).click();
    await expect(last).toBeVisible();
    await expect(last.getByLabel('Face do d20')).toBeVisible();
    await expect(last.getByRole('button', { name: 'Rolar no app' })).toBeVisible();
    await expectChargesScreen(p, `A última carga se foi, dados físicos ${where}`);
    await last.getByLabel('Face do d20').fill('14');
    await last.getByRole('button', { name: 'Confirmar' }).click();
    await expect(last).toBeHidden();
    await expect(gear.getByText(/Tirou 14\./)).toBeVisible();
    await expectChargesScreen(p, `Resultado do d20, Tirou 14 ${where}`);

    // A 1: the staff stays on the sheet as a plain one, with the tag "Sem magia".
    await rowOf(/Cajado de ataque/).getByRole('button', { name: /^Usar / }).click();
    await use.getByRole('button', { name: /^Gastar 1 carga/ }).click();
    await expect(last).toBeVisible();
    await last.getByLabel('Face do d20').fill('1');
    await last.getByRole('button', { name: 'Confirmar' }).click();
    await expect(last).toBeHidden();
    await expect(gear.getByText(/Tirou 1\./)).toBeVisible();
    await expect(rowOf(/Cajado de ataque/).getByText('Sem magia')).toBeVisible();
    await expect(rowOf(/Cajado de ataque/).getByText('Virou um cajado comum.')).toBeVisible();
    await expectChargesScreen(p, `Resultado do d20, Tirou 1 e o item sem magia ${where}`);

    // The item that keeps only its bonus, as the master marked it.
    await expect(rowOf(/Cajado do poder/).getByText('Sem magia')).toBeVisible();
    await expect(rowOf(/Cajado do poder/).getByText('Ficou só o +2 no ataque e no dano.')).toBeVisible();
    await expectChargesScreen(p, `Ficha, o item que ficou só com o bônus ${where}`);

    // A typed 20 on an item that regains charges asks for the face of the die that counts them.
    await rowOf(/Cajado do arcano/).getByRole('button', { name: /^Usar / }).click();
    await use.getByRole('button', { name: /^Gastar 1 carga/ }).click();
    await expect(last).toBeVisible();
    await last.getByLabel('Face do d20').fill('20');
    await last.getByRole('button', { name: 'Confirmar' }).click();
    await expect(last.getByLabel('Face do d12')).toBeVisible();
    await expectChargesScreen(p, `A última carga se foi, a face do dado das cargas ${where}`);
    await last.getByLabel('Face do d12').fill('7');
    await last.getByRole('button', { name: 'Confirmar' }).click();
    await expect(last).toBeHidden();
    await expect(gear.getByText(/Tirou 20\./)).toBeVisible();
    await expectChargesScreen(p, `Resultado do d20, Tirou 20 e as cargas de volta ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`o último d20 e o uso de cargas passam no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro, no desktop' : 'escuro, no celular'}`, { tag: ['@a11y', '@563'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanChargesRollScreens(browser, colorScheme, width);
  });
}

/**
 * "Recuperar a metade" (#563), through the real stack: two shots of the longbow in one combat, the combat over, then the master's
 * sheet with the button on ("Recuperar a metade: 1 peça") and, after the tap, its done state ("Recuperou 1 peça deste combate").
 * The button off during the combat and with nothing spent is in the scan of the items and the unit specs of the panel.
 */
async function scanChargesRecoverScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const table = await tableForCombat(m, p, `Acessibilidade recuperar munição ${Date.now()}`, true, true, {
      sheet: { ...pensantusAttacks, weaponKeys: ['equipment:dagger', 'equipment:longbow'] },
    });
    campaignId = table.campaignId;
    const enc = await beginAttackCombatRPC(m, table, { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
    const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
    const ok = async (res: Awaited<ReturnType<typeof callRPC>>) => expect(res.ok(), await res.text()).toBeTruthy();
    await ok(await callRPC(m, 'meurpg.play.v1.ChargesService/SetAmmunition', { campaignId, characterId: table.characterId, ammoKey: 'equipment:arrow', quantity: 20 }));

    // Two shots, one in each turn of Pensantus: two arrows spent, one comes back.
    const shoot = async () =>
      ok(await callRPC(p, 'meurpg.play.v1.CombatService/RollAttack', { campaignId, encounterId: enc.id, attackerId: id('Pensantus'), attackKey: 'equipment:longbow', targetId: id('Goblin 1'), idempotencyKey: crypto.randomUUID(), d20Face: 12 }));
    await shoot();
    await combatRPC(m, 'EndTurn', { campaignId, encounterId: enc.id, expectedCombatantId: id('Pensantus'), discardPendingDamage: true });
    await passTurnsTo(m, campaignId, 'Pensantus');
    await shoot();
    await combatRPC(m, 'EndEncounter', { campaignId, encounterId: enc.id });

    await openLive(m, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const gear = m.getByRole('region', { name: 'Equipamento' });
    const recover = gear.getByRole('button', { name: /^Recuperar a metade/ });
    await expect(recover).toBeVisible();
    await expect(recover).not.toHaveAttribute('aria-disabled', 'true');
    await expectChargesScreen(m, `Ficha, Recuperar a metade ligado ${where}`);
    await recover.click();
    await expect(gear.getByRole('status').filter({ hasText: 'Recuperou 1 peça deste combate.' })).toBeVisible();
    await expect(recover).toHaveAttribute('aria-disabled', 'true');
    await expectChargesScreen(m, `Ficha, Recuperar a metade feito ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`recuperar a metade da munição passa no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro, no desktop' : 'escuro, no celular'}`, { tag: ['@a11y', '@563'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanChargesRecoverScreens(browser, colorScheme, width);
  });
}

/**
 * The master's "Cargas e munição" where the scan of the panel does not go (#563), through the real stack: nobody in the party has an
 * item with charges (the empty list and "Nenhum item espera o amanhecer."), the sheets that cannot be read (the panel and the long
 * rest's "Amanhecer" row, which stays on and does not claim that no item waits) and a table whose only item is full ("Nenhum item
 * espera o amanhecer." with the list). The read fails through a 503 on the character read of this page.
 */
async function scanChargesPanelStates(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: width <= 390 ? 700 : 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  m.setDefaultTimeout(20_000);
  const where = `(${colorScheme}, ${width}px)`;
  const campaigns: string[] = [];
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const empty = await tableForCombat(m, p, `Acessibilidade cargas vazias ${Date.now()}`);
    campaigns.push(empty.campaignId);

    await openSessionPage(m, empty.campaignId, 'grupo');
    const panel = m.getByRole('region', { name: 'Cargas e munição' });
    await expect(panel.getByText('Nenhum personagem do grupo tem itens com cargas nem munição.')).toBeVisible();
    await expect(panel.getByText('Nenhum item espera o amanhecer.')).toBeVisible();
    await expect(panel.getByRole('button', { name: 'Amanhecer' })).toHaveAttribute('aria-disabled', 'true');
    await expectChargesScreen(m, `Cargas e munição, lista vazia e nenhum item espera o amanhecer ${where}`);

    // The sheets cannot be read: the panel says so, and the long rest asks "Amanhecer" without saying that no item waits.
    const read = '**/meurpg.characters.v1.CharacterService/GetCharacter';
    await m.route(read, (r) => r.fulfill({ status: 503, contentType: 'application/json', body: '{"code":"unavailable","message":"x"}' }));
    await openSessionPage(m, empty.campaignId, 'grupo');
    await expect(panel.getByText('Não foi possível ler as cargas do grupo.')).toBeVisible();
    await expectChargesScreen(m, `Cargas e munição, não foi possível ler ${where}`);
    const rest = m.getByRole('region', { name: 'Descanso' });
    await rest.getByRole('button', { name: 'Descanso longo' }).click();
    const question = rest.getByRole('alertdialog', { name: 'Começar o descanso longo?' });
    await expect(question.getByRole('checkbox', { name: 'Amanhecer' })).toBeChecked();
    await expect(question.getByText('Não foi possível ler os itens do amanhecer.', { exact: false })).toBeVisible();
    await expectChargesScreen(m, `Descanso longo, o Amanhecer sem a leitura das cargas ${where}`);
    await rest.getByRole('button', { name: 'Cancelar' }).click();
    await m.unroute(read);

    // A table whose only item is full: the list shows it, and nothing waits for the dawn.
    const full = await tableForCombat(m, p, `Acessibilidade cargas cheias ${Date.now()}`, true, true, {
      build: toren,
      sheet: { weaponKeys: ['equipment:longsword'], armorKey: 'equipment:chain-mail', magicItems: [{ key: 'item:ring-of-shooting-stars' }] },
    });
    campaigns.push(full.campaignId);
    await openSessionPage(m, full.campaignId, 'grupo');
    await expect(panel.getByText('6 de 6')).toBeVisible();
    await expect(panel.getByText('Nenhum item espera o amanhecer.')).toBeVisible();
    await expect(panel.getByRole('button', { name: 'Amanhecer' })).toHaveAttribute('aria-disabled', 'true');
    await expectChargesScreen(m, `Cargas e munição, nenhum item espera o amanhecer ${where}`);
  } finally {
    for (const campaignId of campaigns) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390]] as const) {
  test(`o painel de cargas e munição vazio, com erro e sem item no amanhecer passa no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro, no desktop' : 'escuro, no celular'}`, { tag: ['@a11y', '@563'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanChargesPanelStates(browser, colorScheme, width);
  });
}

/** The answer of a combat refusal as Connect writes it: `failed_precondition` with the typed detail, the protobuf of `EncounterBlocked` (field 1, the reason's number from combat.proto) in unpadded base64. */
function encounterBlockedAnswer(reason: number) {
  const number = reason < 128 ? [reason] : [(reason & 0x7f) | 0x80, reason >> 7];
  const detail = Buffer.from([0x08, ...number]).toString('base64').replace(/=+$/, '');
  const body = { code: 'failed_precondition', message: 'x', details: [{ type: 'meurpg.play.v1.EncounterBlocked', value: detail }] };
  return { status: 400, contentType: 'application/json', body: JSON.stringify(body) };
}

/**
 * Judges a screen of the potions like every other and, when `E2E_SHOTS_DIR` names a folder, saves its viewport as `565-<screen>-<width>-<scheme>.png`.
 * `screen` ends with the scheme and the width ("... (light, 1280px)") for the judge; the file name takes them once, from the page.
 * A sheet page opens on its header: `gearToTop` brings the equipment section to the top so the shot shows the rows (no dialog is open then).
 */
async function expectConsumableScreen(page: Page, screen: string, options: { gearToTop?: boolean; into?: Locator } = {}): Promise<void> {
  await expectScreenPasses(page, screen);
  const dir = process.env.E2E_SHOTS_DIR;
  if (!dir) {
    return;
  }
  mkdirSync(dir, { recursive: true });
  if (options.gearToTop) {
    await page.getByRole('region', { name: 'Equipamento' }).evaluate((el) => el.scrollIntoView({ block: 'start' }));
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  }
  if (options.into) {
    // A line below the fold (the log's, the effect card) is brought to the middle of the screen so the shot shows it.
    await options.into.first().evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  }
  const width = page.viewportSize()?.width ?? 0;
  const dark = await page.evaluate(() => matchMedia('(prefers-color-scheme: dark)').matches);
  const slug = screen
    .replace(/\s*\((light|dark), \d+px\)$/, '')
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')
    .slice(0, 70);
  await page.screenshot({ path: join(dir, `565-${slug}-${width}-${dark ? 'dark' : 'light'}.png`) });
}

/**
 * The button at rest, for a shot: the pointer that pressed it moves off and the focus leaves it, and the shot waits for the state layer
 * (the veil of hover and focus that makes a pressed button paler) to fade out. Without it a shot taken just after the press shows the
 * button under its own veil.
 */
async function restButton(page: Page, button: Locator): Promise<void> {
  await page.mouse.move(0, 0);
  await button.blur();
  await expect
    .poll(() => button.evaluate((el) => {
      const layer = el.querySelector('.mat-mdc-button-persistent-ripple');
      return layer ? getComputedStyle(layer, '::before').opacity : '0';
    }))
    .toBe('0');
}

/** Puts a character back at its maximum hit points, as the master would correct them. */
async function fullHitPointsRPC(master: Page, campaignId: string, characterId: string): Promise<void> {
  const live = await callRPC(master, 'meurpg.play.v1.PlayService/GetLiveSession', { campaignId });
  expect(live.ok(), await live.text()).toBeTruthy();
  const vitals = ((await live.json()) as { vitals?: { characterId: string; hitPointsMax?: number }[] }).vitals ?? [];
  const max = vitals.find((v) => v.characterId === characterId)?.hitPointsMax ?? 0;
  expect(max).toBeGreaterThan(0);
  await adjustVitalsRPC(master, campaignId, characterId, { hitPointsCurrent: max });
}

/**
 * The potions of the sheet, through the real stack: the owner's locked sheet with its consumable rows (the healing potion twice
 * as one row "×2", a greater one, a resistance, a potion with no effect of its own, next to a ring with charges), the "Usar" sheet of a
 * healing potion, the typed dice ("Digitar os dados", a face outside the die and then the right ones), the notice of the heal, of the
 * resistance and of the potion with only text, the refusal when the server does not answer and the master's "Usar por <personagem>".
 * Giving to another character needs a second player in the party: its list is in the unit specs of the sheet.
 */
async function scanConsumableScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const sheet = {
      weaponKeys: ['equipment:longsword'],
      armorKey: 'equipment:chain-mail',
      magicItems: [
        { key: 'item:potion-of-healing-common' },
        { key: 'item:potion-of-healing-common' },
        { key: 'item:potion-of-healing-greater' },
        { key: 'item:potion-of-healing-superior' },
        { key: 'item:potion-of-resistance-fire' },
        { key: 'item:potion-of-climbing' },
        { key: 'item:ring-of-shooting-stars' },
      ],
    };
    const table = await tableForCombat(m, p, `Acessibilidade poções ${Date.now()}`, true, true, { build: toren, sheet });
    campaignId = table.campaignId;
    // Toren is wounded: the first potion heals for real, and the sheet shows the heart and the sum.
    await adjustVitalsRPC(m, campaignId, table.characterId, { hitPointsCurrent: 30 });
    const route = `/campaigns/${campaignId}/characters/${table.characterId}`;
    // The table lets the players choose and this player prefers the app: the dice first read "O app rola" and "Digitar os dados" is a choice made in the test.
    await setDiceModeRPC(m, campaignId, 'DICE_MODE_PLAYERS_CHOOSE');
    const preferApp = await callRPC(p, 'meurpg.campaigns.v1.CampaignService/SetMyDicePreference', { campaignId, preference: 'DICE_PREFERENCE_APP' });
    expect(preferApp.ok(), await preferApp.text()).toBeTruthy();

    // The owner's locked sheet: one row for the two healing potions, "Usar" on every consumable, the lock line that names them.
    await openLive(p, route);
    const gear = p.getByRole('region', { name: 'Equipamento' });
    const rowOf = (key: string) => gear.locator(`[data-consumable-row="${key}"]`);
    await expect(rowOf('item:potion-of-healing-common').getByText('×2')).toBeVisible();
    // The count is read as "2 unidades" by the visually hidden text, not by a label on a span with no role.
    await expect(rowOf('item:potion-of-healing-common').getByText(', 2 unidades')).toBeAttached();
    await expect(rowOf('item:potion-of-healing-common').getByText('Cura 2d4 + 2')).toBeVisible();
    await expect(rowOf('item:potion-of-climbing').getByText('Só mostra o texto')).toBeVisible();
    await expect(gear.getByText('Travada: usar poções e cargas continua valendo; o resto, só o mestre muda.')).toBeVisible();
    await expectConsumableScreen(p, `Ficha, poções ${where}`, { gearToTop: true });

    // The "Usar" sheet of the healing potion.
    await rowOf('item:potion-of-healing-common').getByRole('button', { name: 'Usar Poção de cura' }).click();
    const use = p.getByRole('dialog', { name: /^Usar / });
    // The sheet learns from the targets read that no combat is running: one line says the turn is not spent, and none says the Action is.
    await expect(use.getByText('Restam 2', { exact: true })).toBeVisible();
    await expect(use.getByText('Fora de combate: não gasta a vez.')).toBeVisible();
    await expect(use.getByText('Gasta a sua ação')).toHaveCount(0);
    await expect(use.getByText('Cura 2d4 + 2')).toBeVisible();
    await expect(use.getByRole('button', { name: 'Beber' })).toBeVisible();
    await expectConsumableScreen(p, `Usar poção, o primeiro estado ${where}`);

    // The app rolls first (the player prefers it); the player types the dice: one field for each die; a face outside the d4 is said, then the right ones drink it.
    await expect(use.getByText('O app rola 2d4 + 2')).toBeVisible();
    await use.getByRole('button', { name: 'Digitar os dados' }).click();
    await use.getByLabel('Dado 1 (d4)').fill('5');
    await expect(use.getByText('Digite um número de 1 a 4')).toBeVisible();
    await expect(use.getByRole('button', { name: 'Beber' })).toHaveAttribute('aria-disabled', 'true');
    await expectConsumableScreen(p, `Usar poção, uma face fora do dado ${where}`);
    await use.getByLabel('Dado 1 (d4)').fill('3');
    await use.getByLabel('Dado 2 (d4)').fill('2');
    await expectConsumableScreen(p, `Usar poção, os dados digitados ${where}`);
    await use.getByRole('button', { name: 'Beber' }).click();
    await expect(use).toBeHidden();
    const notice = gear.locator('.consumable__result');
    await expect(notice).toContainText('Toren recebeu 7 PV.');
    await expect(notice).toContainText('2d4 + 2: 3 + 2 + 2 = 7. Resta 1 Poção de cura.');
    await expect(notice).toHaveClass(/consumable__result--good/);
    await expect(gear.locator('.consumable__result--good')).toHaveCount(1);
    // The focus goes back to the potion's "Usar".
    await expect(rowOf('item:potion-of-healing-common').getByRole('button', { name: 'Usar Poção de cura' })).toBeFocused();
    await expectConsumableScreen(p, `Ficha, a cura feita ${where}`, { gearToTop: true });

    // At full hit points the potion is spent and heals nothing: a neutral notice with its own lead, no success box and no sum.
    await fullHitPointsRPC(m, campaignId, table.characterId);
    await rowOf('item:potion-of-healing-superior').getByRole('button', { name: /^Usar / }).click();
    const full = p.getByRole('dialog', { name: /^Usar / });
    await full.getByRole('button', { name: 'Beber' }).click();
    await expect(full).toBeHidden();
    await expect(gear.locator('.consumable__result')).toContainText('Toren já estava com os PV cheios.');
    await expect(gear.locator('.consumable__result')).toContainText('Nada foi curado, mas a unidade foi gasta.');
    await expect(gear.locator('.consumable__result--good')).toHaveCount(0);
    await expect(gear.locator('.consumable__result mat-icon')).toHaveText('info');
    await expectConsumableScreen(p, `Ficha, a poção bebida com os PV cheios ${where}`, { gearToTop: true });

    // A resistance: the sheet says it lands in "Seus efeitos"; the notice says who drank it.
    await rowOf('item:potion-of-resistance-fire').getByRole('button', { name: /^Usar / }).click();
    const resist = p.getByRole('dialog', { name: /^Usar / });
    await expect(resist.getByText('Quem bebe ganha o efeito “Resistência a fogo” por 1 hora', { exact: false })).toBeVisible();
    await expectConsumableScreen(p, `Usar poção de resistência ${where}`);
    await resist.getByRole('button', { name: 'Beber' }).click();
    await expect(resist).toBeHidden();
    await expect(notice).toContainText('bebeu a Poção de resistência');
    await expectConsumableScreen(p, `Ficha, a resistência bebida ${where}`, { gearToTop: true });

    // A potion with no effect of its own: a neutral notice with the item's text. The sheet does not know of a combat, so its line says the potion costs the action in one.
    await rowOf('item:potion-of-climbing').getByRole('button', { name: /^Usar / }).click();
    const text = p.getByRole('dialog', { name: /^Usar / });
    await expect(text.getByText('Resta 1', { exact: true })).toBeVisible();
    await expectConsumableScreen(p, `Usar poção sem efeito no app ${where}`);
    await text.getByRole('button', { name: 'Beber' }).click();
    await expect(text).toBeHidden();
    await expect(notice).toContainText('O app não aplica este efeito: o mestre e você seguem o texto.');
    await expect(gear.locator('.consumable__text').filter({ hasText: 'Quando você bebe esta poção' })).toBeVisible();
    await expectConsumableScreen(p, `Ficha, a poção que só mostra o texto ${where}`, { gearToTop: true });

    // The server does not answer: the sheet says nothing was spent and keeps the potion.
    const useCall = '**/meurpg.play.v1.ChargesService/UseConsumable';
    await p.route(useCall, (r) => r.fulfill({ status: 503, contentType: 'application/json', body: '{"code":"unavailable","message":"x"}' }));
    await rowOf('item:potion-of-healing-greater').getByRole('button', { name: /^Usar / }).click();
    const failing = p.getByRole('dialog', { name: /^Usar / });
    await failing.getByRole('button', { name: 'Beber' }).click();
    const unreachable = failing.getByRole('alert').filter({ hasText: 'Sem conexão.' });
    await expect(unreachable).toContainText('Sem conexão. Não deu para usar a poção. Nada foi gasto.');
    await expect(unreachable.getByRole('button', { name: 'Tentar de novo' })).toBeVisible();
    // The shot waits for the state the sheet reaches once the call is over: "Beber" is pressable again (while the call is on its way it is the paler, busy one).
    await expect(failing.getByRole('button', { name: 'Beber' })).not.toHaveAttribute('aria-disabled', 'true');
    // A call that sat on the server's side of the line and died there: the sheet does not say nothing was spent.
    await restButton(p, failing.getByRole('button', { name: 'Beber' }));
    await expectConsumableScreen(p, `Usar poção, o servidor não respondeu ${where}`);
    await p.unroute(useCall);
    await p.route(useCall, (r) => r.fulfill({ status: 500, contentType: 'application/json', body: '{"code":"internal","message":"x"}' }));
    await failing.getByRole('button', { name: 'Beber' }).click();
    const unknown = failing.getByRole('alert').filter({ hasText: 'Não sabemos se a unidade foi usada' });
    await expect(unknown).toContainText('Não sabemos se a unidade foi usada: confira a ficha.');
    await expect(unknown).not.toContainText('Nada foi gasto');
    await expect(failing.getByRole('button', { name: 'Beber' })).not.toHaveAttribute('aria-disabled', 'true');
    await restButton(p, failing.getByRole('button', { name: 'Beber' }));
    await expectConsumableScreen(p, `Usar poção, não sabemos se a unidade foi usada ${where}`);
    await p.unroute(useCall);
    await failing.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(failing).toBeHidden();

    // The resistance potion drunk above stands as an effect card in "Seus efeitos" of the live page, as the server words it (the card in the sheet is richer: its name, clock and damage type).
    await openSessionPage(p, campaignId);
    await openSheetTab(p);
    await expect(p.getByRole('heading', { name: 'Seus efeitos' })).toBeVisible();
    // The card is the effect's own: its title, the potion it comes from with the whole length and the time left, and the chip.
    const resistance = p.getByRole('group', { name: 'Resistência a fogo' });
    await expect(resistance).toContainText('Poção de resistência a dano de fogo · por 1 hora · 1 h restantes');
    await expect(resistance.getByRole('listitem')).toHaveText('Resistência: fogo');
    await expectConsumableScreen(p, `Seus efeitos, a resistência da poção ${where}`, { into: resistance });

    // The master acts for the character: "Usar por <personagem>".
    await openLive(m, route);
    const masterGear = m.getByRole('region', { name: 'Equipamento' });
    await masterGear.locator('[data-consumable-row="item:potion-of-healing-greater"]').getByRole('button', { name: /^Usar / }).click();
    const byMaster = m.getByRole('dialog', { name: /^Usar / });
    await expect(byMaster.getByRole('heading', { name: /^Usar por / })).toBeVisible();
    await expectConsumableScreen(m, `Usar por personagem, visto pelo mestre ${where}`);
    await byMaster.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(byMaster).toBeHidden();

    // The last potion of a sheet with no other magic item: the master takes the ring and one healing potion out, and the player drinks the greater one on the locked sheet.
    for (const name of ['Anel de estrelas cadentes', 'Poção de cura']) {
      await masterGear.getByRole('button', { name: `Remover item · ${name}`, exact: true }).click();
      const confirm = m.getByRole('alertdialog', { name: `Remover ${name}?` });
      await confirm.getByRole('button', { name: 'Remover' }).click();
      await expect(confirm).toBeHidden();
      await expect(masterGear.getByRole('button', { name: `Remover item · ${name}`, exact: true })).toHaveCount(0);
    }
    await openLive(p, route);
    await expect(rowOf('item:potion-of-healing-greater')).toBeVisible();
    await expect(gear.locator('[data-consumable-row]')).toHaveCount(1);
    await expect(gear.getByText('Travada: usar poções continua valendo; o resto, só o mestre muda.')).toBeVisible();
    await rowOf('item:potion-of-healing-greater').getByRole('button', { name: /^Usar / }).click();
    const last = p.getByRole('dialog', { name: /^Usar / });
    await last.getByRole('button', { name: 'Digitar os dados' }).click();
    for (const [n, face] of ['1', '2', '3', '4'].entries()) {
      await last.getByLabel(`Dado ${n + 1} (d4)`).fill(face);
    }
    await last.getByRole('button', { name: 'Beber' }).click();
    await expect(last).toBeHidden();
    // The section stays on a locked sheet with no magic item left: the heading, "Nenhum item mágico." and the notice, with the focus on the heading.
    await expect(gear.getByRole('heading', { name: 'Itens mágicos' })).toBeFocused();
    await expect(gear.getByText('Nenhum item mágico.')).toBeVisible();
    await expect(gear.locator('.consumable__result')).toContainText('Era a última unidade.');
    await expectConsumableScreen(p, `Ficha, a última poção bebida ${where}`, { gearToTop: true });
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390], ['light', 768]] as const) {
  test(`as poções da ficha passam no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro' : 'escuro'}, a ${width}px`, { tag: ['@a11y', '@565'] }, async ({ browser }) => {
    test.setTimeout(300_000);
    await scanConsumableScreens(browser, colorScheme, width);
  });
}

/**
 * The potions in a combat, through the real stack: the "Itens" tab on Pensantus's turn (a potion with the mark of the Ação, an
 * oil and a potion with no effect of its own with none), the master acting for Pensantus ("Usar por Pensantus"), the "Usar" sheet, the
 * list of who is next to him (Brisa, down, at 1,5 m), the dice typed, the notice of the heal with the tab folded to "Ação · Usada" (the oil
 * stays open), the oil used with no action, and the log lines (the master's, the giver's and the receiver's, with the numbers; the oil's,
 * with none). Another player's lines, with no number, need a fourth account the e2e table does not have: they are in the unit specs.
 */
async function scanConsumableCombatScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: width >= 768 ? 900 : 844 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  let close: () => Promise<void> = async () => undefined;
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const heal = 'item:potion-of-healing-common';
    const fire = 'item:potion-of-resistance-fire';
    const oil = 'item:oil-of-sharpness';
    const climbing = 'item:potion-of-climbing';
    const table = await tableForCombat(m, p, `Acessibilidade poções no combate ${Date.now()}`, true, true, {
      sheet: { ...pensantusAttacks, magicItems: [{ key: heal }, { key: heal }, { key: heal }, { key: fire }, { key: oil }, { key: oil }, { key: climbing }] },
    });
    campaignId = table.campaignId;
    const brisaPlayer = await thirdPlayer(browser, { m, p, table, campaignId, done: async () => undefined } satisfies TrapTable, brisa, brisaSheet, { colorScheme, width });
    close = brisaPlayer.close;
    // The table lets the players choose and this player prefers the app: the dice first read "O app rola".
    await setDiceModeRPC(m, campaignId, 'DICE_MODE_PLAYERS_CHOOSE');
    const preferApp = await callRPC(p, 'meurpg.campaigns.v1.CampaignService/SetMyDicePreference', { campaignId, preference: 'DICE_PREFERENCE_APP' });
    expect(preferApp.ok(), await preferApp.text()).toBeTruthy();
    // Brisa is at 0 hit points and, to begin with, nobody's neighbour: she comes to Pensantus's side (5, 7) once the list has said so.
    const begun = await beginAttackCombatRPC(m, table, { Pensantus: 20, Brisa: 15, 'Capitão Goblin': 10, 'Goblin 1': 5, 'Goblin 2': 4 });
    await adjustVitalsRPC(m, campaignId, brisaPlayer.characterId, { hitPointsCurrent: 0 });

    // The master acts for Pensantus: "Usar por Pensantus", and the rows of the tab are the player's.
    await openSessionPage(m, campaignId);
    await m.getByRole('button', { name: 'Agir por Pensantus' }).click();
    const masterItems = await openActionTab(m, 'Itens');
    await masterItems.getByRole('button', { name: 'Usar Poção de resistência' }).click();
    const byMaster = m.getByRole('dialog', { name: /^Usar por / });
    await expect(byMaster.getByRole('heading', { name: 'Usar por Pensantus' })).toBeVisible();
    await expectConsumableScreen(m, `Combate, usar por Pensantus, visto pelo mestre ${where}`);
    await byMaster.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(byMaster).toBeHidden();
    await expect(masterItems.locator(`[data-item-row="${heal}"] .row__line`)).toHaveText('Ação · cura 2d4 + 2');
    await expectConsumableScreen(m, `Combate, a aba Itens vista pelo mestre ${where}`);
    // The master completes a "Usar por": the oil takes no action, so the turn stays Pensantus's and the notice is in the master's panel.
    await masterItems.getByRole('button', { name: 'Usar Óleo de precisão' }).click();
    const oilByMaster = m.getByRole('dialog', { name: /^Usar por / });
    await oilByMaster.getByRole('button', { name: 'Usar', exact: true }).click();
    await expect(oilByMaster).toBeHidden();
    await expect(masterItems.locator('.consumable__result')).toContainText('Pensantus usou o Óleo de precisão.');
    await expectConsumableScreen(m, `Combate, o mestre usou o óleo por Pensantus ${where}`);
    await m.getByRole('button', { name: 'Voltar ao mestre' }).click();

    // The player's tab: after the class's and before "Outras", the item's icon, its name with the bold count, and one second line with the mark of the Ação (the oil has none).
    await openSessionPage(p, campaignId);
    const items = await openActionTab(p, 'Itens');
    const rowOf = (key: string) => items.locator(`[data-item-row="${key}"]`);
    await expect(rowOf(heal)).toContainText('Poção de cura');
    await expect(rowOf(heal)).toContainText('×3');
    await expect(rowOf(heal).locator('.row__line')).toHaveText('Ação · cura 2d4 + 2');
    await expect(rowOf(climbing).locator('.row__line')).toContainText('Ação');
    await expect(rowOf(oil).locator('.row__line')).not.toContainText('Ação');
    await expect(rowOf(heal).locator('.row__icon')).toHaveText('science');
    await expectConsumableScreen(p, `Combate, a aba Itens na vez de Pensantus ${where}`);

    // The list could not be read: its own sentence with a control that reads it again, never the words of the dice or of a receiver who left, and "Beber" stays.
    const listCall = '**/meurpg.play.v1.ChargesService/ListConsumableTargets';
    await p.route(listCall, (r) => r.fulfill({ status: 503, contentType: 'application/json', body: '{"code":"unavailable","message":"x"}' }));
    await rowOf(heal).getByRole('button', { name: 'Usar Poção de cura' }).click();
    const alone = p.getByRole('dialog', { name: /^Usar / });
    const noList = alone.getByRole('alert').filter({ hasText: 'Sem a lista.' });
    await expect(noList).toContainText('Sem a lista. Não deu para ver quem pode receber a poção.');
    await expect(alone.getByRole('button', { name: 'Beber' })).not.toHaveAttribute('aria-disabled', 'true');
    // "Dar a…" is dashed (class and block icon, not only aria-disabled) and described by that error.
    const failedGive = alone.getByRole('button', { name: 'Dar a…' });
    await expect(failedGive).toHaveAttribute('aria-disabled', 'true');
    await expect(failedGive).toHaveClass(/mr-button--off/);
    await expect(failedGive.locator('mat-icon')).toHaveText('block');
    await expect(failedGive).toHaveAccessibleDescription(/^Sem a lista\. Não deu para ver quem pode receber a poção\./);
    await expectConsumableScreen(p, `Combate, a lista de quem recebe não foi lida ${where}`);
    await p.unroute(listCall);

    // "Tentar de novo" reads the list again: nobody is at 1,5 m, so "Dar a…" stays dashed with the line that says so, no list and no second reason; "Beber" stays filled.
    await noList.getByRole('button', { name: 'Tentar de novo' }).click();
    await expect(noList).toHaveCount(0);
    await expect(alone.getByText('Restam 3 · em combate, gasta a ação', { exact: true })).toBeVisible();
    await expect(alone.getByText('Ninguém a 1,5 m de você para receber a poção.')).toBeVisible();
    const aloneGive = alone.getByRole('button', { name: 'Dar a…' });
    await expect(aloneGive).toHaveAttribute('aria-disabled', 'true');
    await expect(aloneGive).toHaveClass(/mr-button--off/);
    await expect(aloneGive.locator('mat-icon')).toHaveText('block');
    await expect(aloneGive).toHaveAccessibleDescription('Ninguém a 1,5 m de você para receber a poção.');
    await expect(alone.getByRole('button', { name: 'Beber' })).not.toHaveAttribute('aria-disabled', 'true');
    // The subtitle says the Action is spent; the first choice adds only the reason, with no cost line.
    await expect(alone.getByText('Gasta a sua ação.')).toHaveCount(0);
    await expectConsumableScreen(p, `Combate, ninguém ao lado para receber a poção ${where}`);
    await alone.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(alone).toBeHidden();

    // Brisa comes to Pensantus's side, and a goblin hides beside him: the server sends only who Pensantus sees, and the list does not say someone is missing.
    const brisaId = begun.combatants.find((c) => c.label === 'Brisa')!.id;
    const squareOfBrisa = (col: number, row: number) => ({ campaignId, encounterId: begun.id, combatantId: brisaId, col, row });
    await combatRPC(m, 'MoveCombatant', squareOfBrisa(4, 7));
    const hiddenGoblin = begun.combatants.find((c) => c.label === 'Goblin 1')!.id;
    await combatRPC(m, 'MoveCombatant', { campaignId, encounterId: begun.id, combatantId: hiddenGoblin, col: 5, row: 8 });
    await combatRPC(m, 'SetCombatantHidden', { campaignId, encounterId: begun.id, combatantId: hiddenGoblin, hidden: true });
    // The player's copy of a combat with a hidden creature counts only what the player sees, so no revision of it can be waited for: the page reads the combat again.
    await openSessionPage(p, campaignId);
    await openActionTab(p, 'Itens');

    // "Usar": the sheet says a combat is running and that drinking costs the Action.
    await rowOf(heal).getByRole('button', { name: 'Usar Poção de cura' }).click();
    const use = p.getByRole('dialog', { name: /^Usar / });
    await expect(use.getByText('Restam 3 · em combate, gasta a ação', { exact: true })).toBeVisible();
    const liveGive = use.getByRole('button', { name: 'Dar a…' });
    await expect(liveGive).not.toHaveAttribute('aria-disabled', 'true');
    await expect(liveGive).not.toHaveClass(/mr-button--off/);
    await expect(liveGive.locator('mat-icon')).toHaveText('volunteer_activism');
    await expect(use.getByText('Gasta a sua ação.')).toHaveCount(0);
    await expectConsumableScreen(p, `Combate, usar a poção de cura ${where}`);

    // "Dar a…": Brisa, down, at 1,5 m; in a combat the buttons are "Dar a Brisa" and "Beber eu mesmo" and there is no way back.
    await use.getByRole('button', { name: 'Dar a…' }).click();
    await expect(use.getByRole('radio', { name: /Brisa/ })).toBeChecked();
    await expect(use.getByRole('radio')).toHaveCount(1);
    await expect(use.getByRole('group', { name: 'Dar a quem está ao seu lado' })).toContainText('Caída');
    await expect(use.getByRole('button', { name: 'Dar a Brisa' })).toBeVisible();
    await expect(use.getByRole('button', { name: 'Beber eu mesmo' })).toBeVisible();
    await expect(use.getByRole('button', { name: 'Voltar' })).toHaveCount(0);
    // The cost line comes with the list and says only what the potion does to Brisa: the subtitle said the Action once.
    await expect(use.locator('.cost > span')).toHaveText('A poção age em Brisa.');
    await expect(use.locator('.cost strong')).toHaveCount(0);
    await expect(use.locator('.cost app-economy-mark')).toHaveCount(0);
    // The two halves of the phone's footer are the same width, with the receiver's button at the right.
    if (width < 768) {
      const [receiverBox, selfBox] = await Promise.all([use.getByRole('button', { name: 'Dar a Brisa' }).boundingBox(), use.getByRole('button', { name: 'Beber eu mesmo' }).boundingBox()]);
      expect(Math.abs(receiverBox!.width - selfBox!.width)).toBeLessThanOrEqual(1);
      expect(receiverBox!.x).toBeGreaterThan(selfBox!.x);
    }
    await expectConsumableScreen(p, `Combate, dar a poção a Brisa ${where}`);

    // Brisa walks off for real: the server refuses, the sheet reads the list again, drops her and is back at its first choice with "Dar a…" dashed.
    await combatRPC(m, 'MoveCombatant', squareOfBrisa(9, 7));
    await use.getByRole('button', { name: 'Dar a Brisa' }).click();
    const away = use.getByRole('alert').filter({ hasText: 'Longe demais.' });
    await expect(away).toContainText('Longe demais. Brisa não está mais ao seu lado. Nada foi gasto.');
    await expect(use.getByText('Ninguém a 1,5 m de você para receber a poção.')).toBeVisible();
    await expect(use.getByRole('radio')).toHaveCount(0);
    await expect(use.getByRole('button', { name: 'Dar a…' })).toHaveAttribute('aria-disabled', 'true');
    await expect(use.getByRole('button', { name: 'Beber' })).not.toHaveAttribute('aria-disabled', 'true');
    await restButton(p, use.getByRole('button', { name: 'Beber' }));
    await expectConsumableScreen(p, `Combate, a recusa TARGET_NOT_ADJACENT ${where}`);
    await combatRPC(m, 'MoveCombatant', squareOfBrisa(4, 7));
    await use.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(use).toBeHidden();

    // A unit the sheet holds is taken out of the sheet by the master: the server says it is gone, the page reads the sheet again and the dialog goes on with a unit that is left.
    await openLive(m, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const masterGear = m.getByRole('region', { name: 'Equipamento' });
    await rowOf(heal).getByRole('button', { name: 'Usar Poção de cura' }).click();
    const rebound = p.getByRole('dialog', { name: /^Usar / });
    await rebound.getByRole('button', { name: 'Dar a…' }).click();
    await expect(rebound.getByRole('radio', { name: /Brisa/ })).toBeChecked();
    await masterGear.getByRole('button', { name: 'Remover item · Poção de cura', exact: true }).click();
    const removing = m.getByRole('alertdialog', { name: 'Remover Poção de cura?' });
    await removing.getByRole('button', { name: 'Remover' }).click();
    await expect(removing).toBeHidden();
    await openSessionPage(m, campaignId);
    await rebound.getByRole('button', { name: 'Dar a Brisa' }).click();
    const gone = rebound.getByRole('alert').filter({ hasText: 'Essa poção já foi usada.' });
    await expect(gone).toContainText('Essa poção já foi usada. A ficha foi atualizada.');
    // The call is over: the primary button is pressable again, not the paler busy one.
    await expect(rebound.getByRole('button', { name: 'Dar a Brisa' })).not.toHaveAttribute('aria-disabled', 'true');
    await restButton(p, rebound.getByRole('button', { name: 'Dar a Brisa' }));
    await expect(rebound.getByText('Restam 2 · em combate, gasta a ação', { exact: true })).toBeVisible();
    await expectConsumableScreen(p, `Combate, a recusa ITEM_GONE ${where}`);

    // The refusals the combat has for the turn and the Action: a ban line each, and nothing left to send. The turn is answered to a sheet kept open past its turn,
    // which no screen offers, so the route says it; the Action is real: the master spends Pensantus's while the sheet is open, and the page behind the dialog folds the rows.
    // The goblin that hid beside Pensantus is no longer needed: shown again, the player's copy of the combat counts every creature and its revision can be waited for.
    await waitForEncounterRevision(p, await combatRPC(m, 'SetCombatantHidden', { campaignId, encounterId: begun.id, combatantId: hiddenGoblin, hidden: false }));
    const useCall = '**/meurpg.play.v1.ChargesService/UseConsumable';
    const refusals: [string, number | null, string][] = [
      ['NOT_YOUR_TURN', 10, 'Só na sua vez. Beber ou dar gasta a ação.'],
      ['ACTION_USED', null, 'Ação já usada. Você já usou a ação desta vez.'],
    ];
    const pensantusId = begun.combatants.find((c) => c.label === 'Pensantus')!.id;
    for (const [name, number, words] of refusals) {
      await rebound.getByRole('button', { name: 'Fechar' }).first().click();
      await expect(rebound).toBeHidden();
      await rowOf(heal).getByRole('button', { name: 'Usar Poção de cura' }).click();
      await rebound.getByRole('button', { name: 'Dar a…' }).click();
      if (number === null) {
        await waitForEncounterRevision(p, await combatRPC(m, 'TakeAction', { campaignId, encounterId: begun.id, combatantId: pensantusId, actionKey: 'standard:dodge' }));
      } else {
        await p.route(useCall, (r) => r.fulfill(encounterBlockedAnswer(number)));
      }
      await rebound.getByRole('button', { name: 'Dar a Brisa' }).click();
      // The turn and the Action are the ban line under the choices, kept with the buttons off.
      await expect(rebound.locator('.why')).toContainText(words);
      await expect(rebound.getByRole('button', { name: 'Dar a Brisa' })).toHaveAccessibleDescription(words);
      if (number === null) {
        // The page behind the dialog has folded the rows to "Ação · Usada": the shot is of that state, not of the list before the refusal.
        // The dialog hides the page from the role queries, so the fold is found by its class and its count of rows.
        await expect(p.locator('.mr-fold__button').filter({ hasText: 'Ação · Usada' }).filter({ hasText: '3 itens' })).toBeVisible();
        await expect(rowOf(heal)).toHaveCount(0);
      }
      await expectConsumableScreen(p, `Combate, a recusa ${name} ${where}`);
      if (number !== null) {
        await p.unroute(useCall);
      }
    }
    await rebound.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(rebound).toBeHidden();
    // Back to Pensantus's next turn: Brisa, down, rolls a death save on hers (a 10 is a success, so she stays down), and the rows come out of the fold.
    await passTurnsTo(m, campaignId, 'Brisa');
    await combatRPC(m, 'RollDeathSave', { campaignId, encounterId: begun.id, combatantId: brisaId, d20Face: 10 });
    await passTurnsTo(m, campaignId, 'Pensantus');
    // A new turn opens the tabs at the first one: back to "Itens", where the sheet's re-read shows two units left.
    await openActionTab(p, 'Itens');
    await expect(rowOf(heal)).toContainText('×2');

    // Pensantus cannot act: the rows fold under "Ação · Indisponível" and the reason is said once for the group, in the fold.
    await waitForEncounterRevision(p, await combatRPC(m, 'SetCombatantConditions', { campaignId, encounterId: begun.id, combatantId: pensantusId, conditions: { keys: ['condition:stunned'] } }));
    const unavailable = p.getByRole('button', { name: /^Ação · Indisponível/ });
    await expect(unavailable).toBeVisible();
    await unavailable.click();
    const unavailableRows = p.locator(`#${await unavailable.getAttribute('aria-controls')}`);
    await expect(unavailableRows.locator('.group__why--group')).toHaveCount(1);
    await expect(unavailableRows.locator('.group__why--group')).toContainText('Atordoado');
    const stunnedUse = unavailableRows.getByRole('button', { name: 'Usar Poção de cura' });
    await expect(stunnedUse).toHaveAttribute('aria-disabled', 'true');
    await expect(stunnedUse).toHaveClass(/mr-button--off/);
    await expect(stunnedUse).toHaveAccessibleDescription(/Atordoado/);
    await expectConsumableScreen(p, `Combate, a linha de quem não pode agir aberta ${where}`, { into: unavailableRows.locator('.group__why--group') });
    await waitForEncounterRevision(p, await combatRPC(m, 'SetCombatantConditions', { campaignId, encounterId: begun.id, combatantId: pensantusId, conditions: { keys: [] } }));
    await expect(unavailable).toHaveCount(0);
    await expect(rowOf(heal)).toContainText('×2');

    // The table's app dice come first: the player types them.
    await rowOf(heal).getByRole('button', { name: 'Usar Poção de cura' }).click();
    const give = p.getByRole('dialog', { name: /^Usar / });
    await give.getByRole('button', { name: 'Dar a…' }).click();
    await expect(give.getByText('O app rola 2d4 + 2 para Brisa.')).toBeVisible();
    await give.getByRole('button', { name: 'Digitar os dados' }).click();
    await give.getByLabel('Dado 1 (d4)').fill('3');
    await give.getByLabel('Dado 2 (d4)').fill('2');
    await give.getByRole('button', { name: 'Dar a Brisa' }).click();
    await expect(give).toBeHidden();

    // The notice in the turn, and the Action spent: the potions fold to "Ação · Usada" (closed, with the count of its rows), the oil stays.
    const notice = items.locator('.consumable__result');
    await expect(notice).toContainText('Brisa recebeu 7 PV e acorda.');
    await expect(notice).toContainText('2d4 + 2: 3 + 2 + 2 = 7. Resta 1 Poção de cura.');
    await expect(rowOf(oil)).toBeVisible();
    await expect(rowOf(heal)).toHaveCount(0);
    const spentLine = p.getByRole('button', { name: /^Ação · Usada/ });
    await expect(spentLine).toHaveAttribute('aria-expanded', 'false');
    await expect(spentLine).toContainText('3 itens');
    await expectConsumableScreen(p, `Combate, a cura dada e a ação usada ${where}`);
    await spentLine.click();
    await expect(spentLine).toHaveAttribute('aria-expanded', 'true');
    const spent = p.locator(`#${await spentLine.getAttribute('aria-controls')}`);
    await expect(spent.locator(`[data-item-row="${heal}"]`)).toBeVisible();
    // The rows look spent: the dashed button and the reason on the row; "Usar" opens no sheet with nothing to do.
    const spentUse = spent.getByRole('button', { name: 'Usar Poção de cura' });
    await expect(spentUse).toHaveAttribute('aria-disabled', 'true');
    await expect(spentUse).toHaveClass(/mr-button--off/);
    await expect(spentUse).toHaveAccessibleDescription('A ação desta vez já foi usada.');
    await spentUse.focus();
    await p.keyboard.press('Enter');
    await expect(spentUse).toBeFocused();
    await expectConsumableScreen(p, `Combate, a linha Ação usada aberta ${where}`);

    // The oil takes no action: the sheet says the master rules on the time, and the log line has no number.
    await rowOf(oil).getByRole('button', { name: /^Usar / }).click();
    const oilSheet = p.getByRole('dialog', { name: /^Usar / });
    // Only the oil's sheet is open, so the Enter on the spent row (above) opened none before it.
    await expect(p.getByRole('dialog')).toHaveCount(1);
    await expect(oilSheet.getByText('Não gasta a ação: o mestre decide o tempo que isso leva.')).toBeVisible();
    await expect(oilSheet.getByRole('button', { name: 'Usar', exact: true })).toBeVisible();
    await expectConsumableScreen(p, `Combate, usar o óleo, que não gasta a ação ${where}`);
    // The server lists the whole party for an oil, with no distance and no state: the sheet asks for anyone in the group, not for who is at the side.
    await oilSheet.getByRole('button', { name: 'Dar a…' }).click();
    await expect(oilSheet.getByRole('group', { name: 'Dar a alguém do grupo' })).toContainText('Brisa');
    await expect(oilSheet.getByRole('group', { name: 'Dar a alguém do grupo' })).not.toContainText('A 1,5');
    await expectConsumableScreen(p, `Combate, dar o óleo a alguém do grupo ${where}`);
    await oilSheet.getByRole('button', { name: 'Usar eu mesmo' }).click();
    await expect(oilSheet).toBeHidden();
    await expect(notice).toContainText('Pensantus usou o Óleo de precisão.');
    await expectConsumableScreen(p, `Combate, o óleo usado ${where}`);

    // The log: the numbers for the giver, the receiver and the master; the oil has none for anyone. The line is scrolled into view for the shot.
    const gift = 'Pensantus deu uma Poção de cura a Brisa: 7 PV (2d4 + 2: 3 + 2 + 2)';
    const ownerLog = await openCombatLog(p);
    await expect(ownerLog).toContainText(gift);
    await expect(ownerLog).toContainText('Pensantus usou um Óleo de precisão');
    await expectConsumableScreen(p, `Combate, o registro com a poção, visto pelo dono ${where}`, { into: ownerLog.getByText(gift) });

    await openSessionPage(brisaPlayer.page, campaignId);
    const receiverLog = await openCombatLog(brisaPlayer.page);
    await expect(receiverLog).toContainText(gift);
    await expectConsumableScreen(brisaPlayer.page, `Combate, o registro com a poção, visto por quem a recebeu ${where}`, { into: receiverLog.getByText(gift) });

    await openSessionPage(m, campaignId);
    const mlog = await masterLog(m);
    await expect(mlog).toContainText(gift);
    await expect(mlog).toContainText('Pensantus usou um Óleo de precisão');
    await expectConsumableScreen(m, `Combate, o registro com a poção, visto pelo mestre ${where}`, { into: mlog.getByText(gift) });

    // Out of the combat the list is the whole party, "Voltar" is the way back, and the one line says the turn is not spent (board 565-07 card 4).
    await combatRPC(m, 'EndEncounter', { campaignId, encounterId: begun.id });
    await openLive(p, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const sheetGear = p.getByRole('region', { name: 'Equipamento' });
    await sheetGear.locator(`[data-consumable-row="${fire}"]`).getByRole('button', { name: /^Usar / }).click();
    const outside = p.getByRole('dialog', { name: /^Usar / });
    await outside.getByRole('button', { name: 'Dar a…' }).click();
    await expect(outside.getByRole('group', { name: 'Dar a alguém do grupo' })).toContainText('Brisa');
    await expect(outside.locator('.cost')).toContainText('Fora de combate, não gasta a vez. A poção age em Brisa.');
    await expect(outside.getByRole('button', { name: 'Voltar' })).toBeVisible();
    await expectConsumableScreen(p, `Fora do combate, a lista do grupo com Voltar ${where}`);
    await outside.getByRole('button', { name: 'Voltar' }).click();
    await expect(outside.getByRole('button', { name: 'Dar a…' })).toBeFocused();

    // "Usando…" (board 07-5): the call is held, the sheet says it is using and offers nothing else; then the server is out and the notice comes back.
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await p.route(useCall, async (r) => {
      await held;
      await r.fulfill({ status: 503, contentType: 'application/json', body: '{"code":"unavailable","message":"x"}' });
    });
    await outside.getByRole('button', { name: 'Beber', exact: true }).click();
    const using = outside.getByRole('button', { name: 'Usando…' });
    await expect(using.locator('.go__spin')).toBeVisible();
    // A ring, not a hairline: the label of a button is inline, so the ring has to say it takes its box.
    await expect(using.locator('.go__spin')).toHaveJSProperty('offsetWidth', 18);
    await expect(using.locator('.go__spin')).toHaveJSProperty('offsetHeight', 18);
    await expect(using).toBeVisible();
    await expect(using).toHaveAttribute('aria-disabled', 'true');
    await expectConsumableScreen(p, `Fora do combate, usando ${where}`);
    release();
    await expect(outside.getByRole('alert').filter({ hasText: 'Sem conexão.' })).toBeVisible();
    await p.unroute(useCall);
    await outside.getByRole('button', { name: 'Fechar' }).first().click();
    await expect(outside).toBeHidden();

    // TARGET_DEAD on the real stack: in a second combat Brisa is put down at Pensantus's side and the master rolls two of her death saves (the face 5 fails)
    // as the turns come round. On his third turn the sheet of the potion is opened and Goblin 1 hits her where she lies: damage at 0 hit points is the third
    // failure, so the sheet, still open on that turn, gives her the potion.
    const second = await beginAttackCombatRPC(m, table, { Pensantus: 20, Brisa: 15, 'Capitão Goblin': 10, 'Goblin 1': 5, 'Goblin 2': 4 }, { ...attackCombatSquares, Pensantus: [5, 7], Brisa: [4, 7], 'Goblin 1': [3, 7] });
    await adjustVitalsRPC(m, campaignId, brisaPlayer.characterId, { hitPointsCurrent: 0 });
    const brisaSecond = second.combatants.find((c) => c.label === 'Brisa')!.id;
    await openSessionPage(p, campaignId);
    for (let save = 1; save <= 2; save++) {
      await passTurnsTo(m, campaignId, 'Brisa');
      const rolled = await combatRPC(m, 'RollDeathSave', { campaignId, encounterId: second.id, combatantId: brisaSecond, d20Face: 5 });
      expect(rolled.combatants.find((c) => c.id === brisaSecond)!.deathFailures ?? 0, `Brisa after save ${save}`).toBe(save);
      await passTurnsToAndWait(m, campaignId, 'Pensantus', p);
    }
    const secondItems = await openActionTab(p, 'Itens');
    await secondItems.locator(`[data-item-row="${heal}"]`).getByRole('button', { name: 'Usar Poção de cura' }).click();
    const dying = p.getByRole('dialog', { name: /^Usar / });
    await dying.getByRole('button', { name: 'Dar a…' }).click();
    await expect(dying.getByRole('radio', { name: /Brisa/ })).toBeChecked();
    await goblinHits({ m, campaignId }, 1, 'Brisa', [19, 18]);
    // The third failure leaves her "Morrendo" for the master, who has not confirmed the death: the combat already refuses her as a receiver.
    const brisaNow = (await getEncounterRPC(m, campaignId)).combatants.find((c) => c.id === brisaSecond)!;
    expect(brisaNow.state, 'Brisa after the damage').toBe('COMBATANT_STATE_DYING');
    await dying.getByRole('button', { name: 'Dar a Brisa' }).click();
    const dead = dying.getByRole('alert').filter({ hasText: 'Brisa morreu.' });
    await expect(dead).toContainText('Brisa morreu. Não dá para dar a poção a quem morreu. Nada foi gasto.');
    await expect(dying.getByRole('radio')).toHaveCount(0);
    await expect(dying.getByRole('button', { name: 'Dar a…' })).toHaveAttribute('aria-disabled', 'true');
    // The call and the list read that follows it are over: "Beber" is pressable again, not the paler busy one.
    await expect(dying.getByRole('button', { name: 'Beber' })).not.toHaveAttribute('aria-disabled', 'true');
    await restButton(p, dying.getByRole('button', { name: 'Beber' }));
    await expectConsumableScreen(p, `Combate, a recusa TARGET_DEAD ${where}`);
  } finally {
    await close();
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, width] of [['light', 1280], ['dark', 390], ['light', 768]] as const) {
  test(`as poções no combate passam no axe e nas conferências de layout no tema ${colorScheme === 'light' ? 'claro' : 'escuro'}, a ${width}px`, { tag: ['@a11y', '@565'] }, async ({ browser }) => {
    test.setTimeout(420_000);
    await scanConsumableCombatScreens(browser, colorScheme, width);
  });
}

test('a sintonização passa no axe e nas conferências de layout no tema claro, no desktop', { tag: ['@a11y', '@561'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanAttunementScreens(browser, 'light', 1280);
});

test('a sintonização passa no axe e nas conferências de layout no tema escuro, no celular', { tag: ['@a11y', '@561'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanAttunementScreens(browser, 'dark', 390);
});

/**
 * The attunement screens of the boards (#561), through the real stack, each judged by axe and the layout checks and
 * saved at 390, 768 and 1280 px (`E2E_SHOTS_DIR`) with 2x crops of the chips, the lock line and the rest sheet's row.
 */
async function scanAttunementBoards(browser: Browser, colorScheme: 'light' | 'dark'): Promise<void> {
  const viewport = attViewport(1280);
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport, ...attunementScale });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport: attViewport(390), ...attunementScale });
  const m = await master.newPage();
  const p = await player.newPage();
  let outsider: Awaited<ReturnType<typeof secondPlayer>> | undefined;
  let campaignId = '';
  const everyWidth = async (page: Page, name: string, what: string, at: () => Locator) => {
    for (const width of ATT_WIDTHS) {
      await page.setViewportSize(attViewport(width));
      await expectScreenPasses(page, `${what} (${colorScheme}, ${width}px)`);
      await shootAtt(page, name, width, colorScheme, at());
    }
  };
  try {
    await m.goto('/');
    await p.goto('/');
    const sheet = {
      weaponKeys: ['equipment:longsword'],
      armorKey: 'equipment:studded-leather-armor',
      itemBonuses: [{ key: 'equipment:longsword', bonus: 3, requiresAttunement: true }, { key: 'equipment:studded-leather-armor', bonus: 2 }],
      magicItems: [
        { key: 'item:ring-of-protection' },
        { key: 'item:cloak-of-elvenkind' },
        { key: 'item:pearl-of-power' },
        { key: 'item:ring-of-shooting-stars' },
        { key: 'item:boots-of-elvenkind' },
      ],
    };
    const table = await tableForCombat(m, p, `Quadros da sintonização ${Date.now()}`, true, true, { build: toren, sheet });
    campaignId = table.campaignId;
    const route = `/campaigns/${campaignId}/characters/${table.characterId}`;
    await openLive(p, route);
    await openLive(m, route);
    const gearOf = (page: Page) => page.getByRole('region', { name: 'Equipamento' });

    // The owner, outside a rest: the list, the chips on the gear, the lock line, "Muda num descanso".
    await expect(gearOf(p).getByText('Muda num descanso')).toBeVisible();
    await everyWidth(p, 'ficha-dono', 'A ficha do dono, itens mágicos e sintonia', () => gearOf(p));
    // The chip on its row and the magic items' rows (icon, reason line), at the narrowest and the widest.
    for (const width of [390, 1280]) {
      for (const [page, who] of [[p, 'dono'], [m, 'mestre']] as const) {
        await page.setViewportSize(attViewport(width));
        await cropAtt(gearOf(page).locator('.gear-row').filter({ hasText: 'Espada longa' }), `chip-peca-${who}-${width}`, colorScheme);
        await cropAtt(gearOf(page).locator('.magic'), `itens-magicos-${who}-${width}`, colorScheme);
      }
    }
    await cropAtt(gearOf(p).getByRole('list', { name: 'Legenda dos selos' }), 'legenda-selos', colorScheme);
    await cropAtt(gearOf(p).locator('.gear__lock'), 'linha-travada', colorScheme);

    // The master: the same list with the menus.
    await everyWidth(m, 'ficha-mestre', 'A ficha do mestre, itens mágicos com os menus', () => gearOf(m));

    // Each sheet is opened at the width it is judged at (a phone gets the bottom sheet, a tablet and up the dialog).
    const sheetShots = async (page: Page, name: string, what: string, open: () => Promise<Locator>, close: () => Promise<void>) => {
      for (const width of ATT_WIDTHS) {
        await page.setViewportSize(attViewport(width));
        const at = await open();
        await expectScreenPasses(page, `${what} (${colorScheme}, ${width}px)`);
        await shootAtt(page, name, width, colorScheme, at);
        await close();
      }
    };
    const picker = m.getByRole('dialog', { name: 'Adicionar item mágico' });
    const openPicker = async () => {
      await gearOf(m).getByRole('button', { name: 'Adicionar item mágico' }).click();
      await expect(picker.getByRole('radio').first()).toBeVisible();
      return picker;
    };
    const closeByEscape = async (page: Page, sheet: Locator) => {
      await page.keyboard.press('Escape');
      await expect(sheet).toBeHidden();
    };
    await sheetShots(m, 'adicionar-item', 'O seletor de item mágico', openPicker, () => closeByEscape(m, picker));
    await sheetShots(
      m,
      'adicionar-item-sem-resultado',
      'O seletor, busca sem resultado',
      async () => {
        await openPicker();
        await picker.getByRole('searchbox').fill('espada +2');
        await expect(picker.getByText('Nenhum item mágico com “espada +2”.')).toBeVisible();
        return picker;
      },
      () => closeByEscape(m, picker),
    );

    // The master's attunement sheet: first nothing attuned, then the sword, the ring and the cloak (the limit), the pearl refused.
    const att = m.getByRole('dialog', { name: /^Sintonização/ });
    const openAtt = async () => {
      await gearOf(m).getByRole('button', { name: 'Mudar sintonização' }).click();
      await expect(att).toBeVisible();
      return att;
    };
    await sheetShots(m, 'sintonizacao-mestre', 'A sintonização do mestre', openAtt, () => closeByEscape(m, att));
    await m.setViewportSize(attViewport(1280));
    await openAtt();
    for (const [verb, name] of [['Sintonizar', 'Anel de proteção'], ['Sintonizar', 'Espada longa'], ['Sintonizar', 'Manto élfico']]) {
      await att.getByRole('button', { name: new RegExp(`^${verb} ${name}`) }).click();
      await expect(att.getByRole('button', { name: new RegExp(`^Encerrar ${name}`) })).toBeVisible();
    }
    await closeByEscape(m, att);
    await sheetShots(m, 'sintonizacao-no-limite-mestre', 'A sintonização do mestre no limite de 3, com o item que o personagem não cumpre', openAtt, () => closeByEscape(m, att));

    // "Remover item": attuned (the count goes down) and not attuned.
    const removeShots = async (name: string, screen: string, what: string, words?: string) => {
      const dialog = m.getByRole('alertdialog', { name: `Remover ${name}?` });
      await sheetShots(
        m,
        screen,
        what,
        async () => {
          await gearOf(m).getByRole('button', { name: `Remover item · ${name}` }).click();
          if (words) {
            await expect(dialog).toContainText(words);
          }
          return dialog;
        },
        async () => {
          await dialog.getByRole('button', { name: 'Cancelar' }).click();
          await expect(dialog).toBeHidden();
        },
      );
    };
    await removeShots('Anel de proteção', 'remover-item-sintonizado', 'Remover item sintonizado', 'Sintonizados 3 → 2');
    await removeShots('Botas élficas', 'remover-item', 'Remover item sem sintonia');

    // The rests: at each width the owner reads the section at the limit, then with a free place after the master ends the
    // cloak, then attunes (the window is spent), and the master's next rest opens another.
    const restSheet = p.getByRole('dialog', { name: 'Gastar dados de vida' });
    const section = restSheet.getByRole('region', { name: 'Sintonização' });
    for (const width of ATT_WIDTHS) {
      await m.setViewportSize(attViewport(1280));
      await openSessionPage(m, campaignId, 'grupo');
      const card = m.getByRole('region', { name: 'Descanso' });
      await card.getByRole('button', { name: 'Descanso curto' }).click();
      await card.getByRole('alertdialog', { name: 'Começar o descanso curto?' }).getByRole('button', { name: 'Descansar' }).click();
      await expect(card.getByText('Descanso curto feito.').first()).toBeVisible();
      const openRest = async () => {
        await p.setViewportSize(attViewport(width));
        await openSessionPage(p, campaignId);
        await openSheetTab(p);
        await p.getByRole('button', { name: 'Gastar dados de vida' }).click();
        await expect(restSheet).toBeVisible();
      };
      await openRest();
      await expect(section).toContainText('Sintonizados: 3 de 3');
      await expectScreenPasses(p, `A folha do descanso curto, o dono no limite (${colorScheme}, ${width}px)`);
      await shootAtt(p, 'sintonia-no-descanso-limite', width, colorScheme, section);
      await restSheet.locator('button', { hasText: 'Fechar' }).click();
      await expect(restSheet).toBeHidden();

      // The master ends the cloak: the owner has a free place.
      await m.setViewportSize(attViewport(1280));
      await openLive(m, route);
      await openAtt();
      await att.getByRole('button', { name: 'Encerrar Manto élfico' }).click();
      await expect(att.getByRole('button', { name: 'Sintonizar Manto élfico' })).toBeVisible();
      await closeByEscape(m, att);
      await openRest();
      await expect(section).toContainText('Sintonizados: 2 de 3');
      await expectScreenPasses(p, `A folha do descanso curto, com uma vaga (${colorScheme}, ${width}px)`);
      await shootAtt(p, 'sintonia-no-descanso', width, colorScheme, section);
      if (width === 390) {
        await cropAtt(section.getByRole('listitem').filter({ hasText: 'Pérola do poder' }), 'linha-do-descanso', colorScheme);
        await cropAtt(section.locator('.att__head'), 'cabecalho-do-descanso', colorScheme);
        await cropAtt(section.getByRole('listitem').filter({ hasText: 'Manto élfico' }), 'icone-do-descanso', colorScheme);
      }
      await section.getByRole('button', { name: 'Sintonizar Manto élfico' }).click();
      const used = restSheet.getByText('A sintonização deste descanso foi usada.');
      await expect(used).toBeVisible();
      await expectScreenPasses(p, `A folha do descanso curto, a sintonização usada (${colorScheme}, ${width}px)`);
      await shootAtt(p, 'sintonia-usada', width, colorScheme, used);
      await restSheet.locator('button', { hasText: 'Fechar' }).click();
      await expect(restSheet).toBeHidden();
    }

    // Another player reads none of it.
    outsider = await secondPlayer(browser, m, campaignId, toren, {}, { storageState: authStatePath('E-mail Não Verificado'), colorScheme, viewport: attViewport(390), ...attunementScale });
    // Their sheet route is refused: nothing about items or attunement shows.
    await openLive(outsider.page, route);
    await expect(outsider.page.getByRole('heading', { name: 'Personagem não encontrado' })).toBeVisible();
    await expect(outsider.page.getByText('Itens mágicos')).toHaveCount(0);
    await expect(outsider.page.getByText(/^Sintonizados:/)).toHaveCount(0);
    await expect(outsider.page.getByRole('button', { name: /sintoniz/i })).toHaveCount(0);
    await everyWidth(outsider.page, 'ficha-outro-jogador', 'O que outro jogador vê de Toren, sem itens nem sintonia', () => outsider!.page.locator('main').first());

    // A dead character: the owner has no controls, and the sheet says so.
    const dead = await callRPC(m, 'meurpg.characters.v1.CharacterService/MarkCharacterDead', { campaignId, characterId: table.characterId });
    expect(dead.ok(), await dead.text()).toBeTruthy();
    await openLive(p, route);
    await expect(gearOf(p).getByRole('button', { name: /^Remover item/ })).toHaveCount(0);
    await everyWidth(p, 'ficha-personagem-morto', 'A ficha do personagem morto, sem controles de itens', () => gearOf(p));
  } finally {
    if (outsider) {
      await outsider.close();
    }
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [colorScheme, theme] of [['light', 'claro'], ['dark', 'escuro']] as const) {
  test(`as telas dos quadros da sintonização passam no axe e nas conferências de layout no tema ${theme}, em 390, 768 e 1280`, { tag: ['@a11y', '@561'] }, async ({ browser }) => {
    test.setTimeout(600_000);
    await scanAttunementBoards(browser, colorScheme);
  });
}

/** The weapon marks (#585): the chips on the gear and attacks, the weapon's "⋮" menu for the owner and the master, never for another player. */
async function scanWeaponMarksScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: 900 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport, ...featShotScale });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  let outsider: Awaited<ReturnType<typeof secondPlayer>> | undefined;
  try {
    await m.goto('/');
    await p.goto('/');
    const marked = {
      weaponKeys: ['equipment:longsword', 'equipment:mace'],
      armorKey: 'equipment:chain-mail',
      shield: true,
      carriedKeys: ['equipment:mace'],
      weaponMarks: [{ weaponKey: 'equipment:longsword', silvered: true, magical: true }, { weaponKey: 'equipment:mace', adamantine: true }],
    };
    const table = await tableForCombat(m, p, `Acessibilidade marcas das armas ${Date.now()}`, true, true, { build: toren, sheet: marked });
    campaignId = table.campaignId;

    // The owner: the tags in words on both groups of the gear, and the grid.
    await openLive(p, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const equipment = p.getByRole('region', { name: 'Equipamento' });
    await expect(equipment.getByRole('list', { name: 'Marcas da arma' })).toHaveCount(2);
    // The chips carry the word for a screen reader; the legend under the list shows it.
    const marksLists = equipment.getByRole('list', { name: 'Marcas da arma' });
    await expect(marksLists.getByText('Prateada')).toHaveCount(1);
    await expect(marksLists.getByText('Adamantina')).toHaveCount(1);
    const legend = equipment.getByRole('list', { name: 'Legenda dos selos' });
    await expect(legend.getByText('Prateada')).toBeVisible();
    await expect(legend.getByText('Adamantina')).toBeVisible();
    await expectScreenPasses(p, `Ficha, marcas nas armas ${where}`);
    // The table is in play, so the owner's sheet is locked: no "⋮" for the owner, and a line says who marks.
    await expect(equipment.getByRole('button', { name: /^Marcas · / })).toHaveCount(0);
    await expect(equipment.getByText('Travada: equipar e guardar continuam valendo; marcas, bônus e itens mágicos, só o mestre muda.')).toBeVisible();

    // The master edits at any time: the weapon's "⋮" opens its marks, then a saved mark.
    await openLive(m, `/campaigns/${campaignId}/characters/${table.characterId}`);
    const masterEquipment = m.getByRole('region', { name: 'Equipamento' });
    await masterEquipment.getByRole('button', { name: 'Marcas · Espada longa' }).click();
    const sheet = m.getByRole('dialog', { name: 'Marcas · Espada longa' });
    await expect(sheet.getByRole('checkbox', { name: /^Prateada/ })).toBeChecked();
    await expect(sheet.getByRole('checkbox', { name: /^Adamantina/ })).not.toBeChecked();
    await expectScreenPasses(m, `Ficha do mestre, Marcas da arma ${where}`);
    await sheet.getByRole('checkbox', { name: /^Adamantina/ }).check();
    await sheet.getByRole('button', { name: 'Salvar', exact: true }).click();
    await expect(sheet).toHaveCount(0);
    await expect(masterEquipment.getByRole('status').filter({ hasText: 'Marcas e bônus salvos.' })).toBeVisible();
    await expect(masterEquipment.getByRole('button', { name: 'Marcas · Espada longa' })).toBeFocused();

    // Another player never sees the grid, nor the marks.
    outsider = await secondPlayer(browser, m, campaignId, toren, {}, { storageState: authStatePath('E-mail Não Verificado'), colorScheme, viewport });
    await openLive(outsider.page, `/campaigns/${campaignId}/characters/${table.characterId}`);
    await expect(outsider.page.getByRole('button', { name: /^Marcas · / })).toHaveCount(0);
    await expect(outsider.page.getByRole('dialog', { name: /^Marcas · / })).toHaveCount(0);
    await expect(outsider.page.getByText('Prateada')).toHaveCount(0);
    await expectScreenPasses(outsider.page, `Ficha de outro jogador, sem as marcas ${where}`);

    // The combat: the tags on the gear row of the fold.
    await beginAttackCombatRPC(m, table, { Toren: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
    await openSessionPage(p, campaignId);
    const tab = await openActionTab(p, 'Ataques');
    await expect(tab.getByRole('button', { name: 'Sacar ou guardar' })).toBeVisible();
    await expect(tab.getByRole('list', { name: 'Marcas da arma' }).first()).toBeVisible();
    await expectScreenPasses(p, `Combate, marcas das armas ${where}`);
  } finally {
    if (outsider) {
      await outsider.close();
    }
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

test('as marcas das armas passam no axe e nas conferências de layout no tema claro, no desktop', { tag: ['@a11y', '@585'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  await scanWeaponMarksScreens(browser, 'light', 1280);
});

test('as marcas das armas passam no axe e nas conferências de layout no tema escuro, no celular', { tag: ['@a11y', '@585'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  await scanWeaponMarksScreens(browser, 'dark', 390);
});

// The weapons list of the sheet editor (#580, board 580-16, state 4): the table's group first with its book icon, a rule between the
// two groups, "Do SRD" second, and the helper line under the field stays in sight above the open list.
async function scanWeaponsList(browser: Browser, colorScheme: 'light' | 'dark', width: number, height?: number): Promise<void> {
  const viewport = height === undefined ? sizeOf(width) : { width, height };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px${height === undefined ? '' : `, ${height}px de altura`})`;
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const table = await tableForLevelUp(m, p, `Acessibilidade armas ${Date.now()}`, { build: levelUpToren, session: false, milestone: false });
    await createEntryRPC(m, table.campaignId, 'tableWeapon', { namePt: 'Machado de Lenhador', category: 'WEAPON_CATEGORY_SIMPLE', damage: '1d6', damageType: 'damage-type:slashing', properties: [], weightOz: 80, priceCp: 700 });
    await open(p, `/campaigns/${table.campaignId}/characters/${table.characterId}/edit`);
    await p.getByRole('tab', { name: 'Equipamento' }).click();
    const select = p.getByRole('combobox', { name: 'Armas', exact: true });
    await select.scrollIntoViewIfNeeded();
    await select.click();
    await expect(p.getByRole('option', { name: /Machado de Lenhador/ })).toBeVisible();
    // The panel is in the page, and visible, a few frames before the overlay places it (it is at the top of the window until then):
    // measure once it stands under the helper line, which is where the list is placed.
    await expect.poll(
      () => p.evaluate(() => {
        const hint = [...document.querySelectorAll('mat-hint')].find((h) => h.textContent?.includes('Escolha quantas quiser'))!;
        return document.querySelector('.mr-weapons-panel')!.getBoundingClientRect().top - hint.getBoundingClientRect().bottom;
      }),
      { message: `a lista é posicionada abaixo da linha de ajuda ${where}`, timeout: 10_000 },
    ).toBeGreaterThanOrEqual(0);
    const list = await p.evaluate(() => {
      const label = (g: Element) => g.querySelector('.mat-mdc-optgroup-label')!;
      const groups = [...document.querySelectorAll('.mr-weapons-panel mat-optgroup')];
      const hint = [...document.querySelectorAll('mat-hint')].find((h) => h.textContent?.includes('Escolha quantas quiser'))!;
      const at = hint.getBoundingClientRect();
      const top = document.elementFromPoint(at.left + at.width / 2, at.top + at.height / 2);
      return {
        labels: groups.map((g) => label(g).textContent!.replace(/menu_book/, '').replace(/\s+/g, ' ').trim()),
        icons: groups.map((g) => label(g).querySelector('mat-icon')?.textContent?.trim() ?? ''),
        rules: groups.map((g) => getComputedStyle(g, '::before').height),
        iconBeforeText: (() => {
          const icon = label(groups[0]).querySelector('mat-icon')!.getBoundingClientRect();
          const range = document.createRange();
          const words = [...label(groups[0]).querySelector('.mdc-list-item__primary-text')!.childNodes].find((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim() !== '')!;
          range.selectNodeContents(words);
          return icon.right <= range.getBoundingClientRect().left;
        })(),
        hintCovered: !!top?.closest('.mr-weapons-panel'),
        hintAbovePanel: document.querySelector('.mr-weapons-panel')!.getBoundingClientRect().top - at.bottom,
      };
    });
    expect(list.labels, `a lista abre com o grupo da mesa e depois o do SRD ${where}`).toEqual(['Da mesa', 'Do SRD']);
    expect(list.icons, `só o rótulo "Da mesa" tem o ícone de livro ${where}`).toEqual(['menu_book', '']);
    expect(list.iconBeforeText, `o ícone vem antes do rótulo ${where}`).toBe(true);
    expect(list.rules, `uma linha separa os dois grupos ${where}`).toEqual(['auto', '1px']);
    expect(list.hintCovered, `a linha de ajuda do campo não fica atrás da lista ${where}`).toBe(false);
    expect(list.hintAbovePanel, `a lista abre abaixo da linha de ajuda ${where}`).toBeGreaterThanOrEqual(0);
    await expectScreenPasses(p, `Editar ficha, a lista de armas aberta ${where}`);
  } finally {
    await Promise.all([master.close(), player.close()]);
  }
}

test('a lista de armas do editor, com o grupo da mesa, a linha entre os grupos e a ajuda à vista, passa no axe e nas conferências de layout no tema claro, no celular', { tag: ['@a11y', '@MR-025', '@MR-040'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanWeaponsList(browser, 'light', 390);
});

test('a lista de armas do editor, com o grupo da mesa, a linha entre os grupos e a ajuda à vista, passa no axe e nas conferências de layout no tema escuro, no tablet', { tag: ['@a11y', '@MR-025', '@MR-040'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanWeaponsList(browser, 'dark', 768);
});

// The list opens under the helper line whatever the height of the window and wherever the field stands in it: with little room
// below the field the list is shorter and the field is brought to the middle, and the list never covers "Escolha quantas quiser.".
for (const [scheme, width, label] of [['light', 390, 'no tema claro, no celular'], ['dark', 768, 'no tema escuro, no tablet'], ['light', 1280, 'no tema claro, no desktop']] as const) {
  test(`a lista de armas do editor abre abaixo da linha de ajuda, também com a janela baixa, ${label}`, { tag: ['@a11y', '@MR-025', '@MR-040'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await scanWeaponsList(browser, scheme, width, 600);
  });
}

// "A arma mudou." on the sheet of a character who carries the table's axe and a shield (#580, board 580-16, state 8): the master puts
// "Duas mãos" on the axe, so the shield stands idle. The owner and the master read it in the changed-content notice, with the AC
// before and after (the "after" is the number the sheet shows now), and "Pendências de regra" gets no new row. A change of damage
// alone says nothing.
async function issueRows(page: Page): Promise<number> {
  return page.getByRole('note', { name: 'Pendências de regra' }).locator('li').count();
}

async function scanAxeTurnedTwoHanded(browser: Browser, colorScheme: 'light' | 'dark', width: number, reader: 'owner' | 'master' | 'locked-owner'): Promise<void> {
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport: sizeOf(width) });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport: sizeOf(width) });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${reader === 'master' ? 'mestre' : reader === 'owner' ? 'dono' : 'dono, ficha travada'}, ${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const table = await axeAndShieldTable(m, p, `Acessibilidade arma de duas mãos ${Date.now()}`);
    campaignId = table.campaignId;
    // A table in play locks the owner's sheet: the master adjusts what the rules say, the owner still equips and stows.
    if (reader === 'locked-owner') {
      await startSessionRPC(m, table.campaignId);
    }
    const page = reader === 'master' ? m : p;
    const route = `/campaigns/${table.campaignId}/characters/${table.characterId}`;
    // The sheet fits the table as it stands: no notice, and the rows of "Pendências de regra" are the ones it already has.
    await open(page, route);
    await expect(page.getByText('A arma mudou.')).toHaveCount(0);
    const rowsBefore = await issueRows(page);
    // A change of damage alone is no change the sheet has to say.
    await editAxe(m, table, 'damage');
    await open(page, route);
    await expect(page.getByText('A arma mudou.'), `a mudança só do dano não avisa ${where}`).toHaveCount(0);
    await editAxe(m, table, 'two-handed');
    await open(page, route);

    const notice = page.locator('app-changed-content section.change');
    await expect(notice).toHaveCount(1);
    await expect(notice.locator('.change__text strong')).toHaveText('A arma mudou.');
    await expect(notice.locator('.change__text')).toContainText(`O mestre mudou a arma ${AXE_NAME} em `);
    await expect(notice.locator('.change__text')).toContainText('Os números da ficha já usam as regras novas. O que não combina mais:');
    const sentence = await notice.locator('li').innerText();
    const ac = /^A arma Machado de Lenhador passou a exigir as duas mãos\. Com ela em uso, o escudo de Toren não conta na CA \(CA[\s\u00a0](\d+)[\s\u00a0]→[\s\u00a0](\d+)\)\.$/.exec(sentence);
    expect(ac, `a frase do quadro, lida: "${sentence}" ${where}`).not.toBeNull();
    const [withShield, withoutShield] = [Number(ac![1]), Number(ac![2])];
    expect(withShield - withoutShield, `o escudo vale 2 de CA ${where}`).toBe(2);
    await expect(page.locator('.shield__number'), `a CA da ficha é a de depois ${where}`).toHaveText(String(withoutShield));
    // Not a pending issue: the rows of "Pendências de regra" are the same as before the edit.
    expect(await issueRows(page), `"Pendências de regra" não ganha linha ${where}`).toBe(rowsBefore);
    await expect(page.getByRole('note', { name: 'Pendências de regra' }).getByText(/duas mãos|escudo/)).toHaveCount(0);

    // The board's rhythm: 8 px between the lines, the sentence and the button.
    const gaps = await notice.evaluate((el) => {
      const top = (n: Element) => n.getBoundingClientRect().top;
      const bottom = (n: Element) => n.getBoundingClientRect().bottom;
      const text = el.querySelector('.change__text')!;
      const list = el.querySelector('ul')!;
      const button = el.querySelector('button')!;
      return { textToList: top(list) - bottom(text), listToButton: top(button) - bottom(list), buttonHeight: button.getBoundingClientRect().height };
    });
    expect(gaps.textToList, `8 px entre a frase e a lista ${where}`).toBe(8);
    expect(gaps.listToButton, `8 px entre a lista e o botão ${where}`).toBe(8);
    expect(gaps.buttonHeight, `o botão tem 44 px ${where}`).toBe(44);
    await expectScreenPasses(page, `Ficha com "A arma mudou." ${where}`);

    // "Ver o que mudou" says the same sentence, who adjusts and when the notice goes.
    await notice.getByRole('button', { name: 'Ver o que mudou' }).click();
    const sheet = page.locator('app-changed-content-sheet');
    await expect(sheet.getByRole('heading', { name: `O que mudou: ${AXE_NAME}` })).toBeVisible();
    await expect(sheet.locator('li').first()).toHaveText(sentence);
    // The shield notice is about gear: the sheet's owner stows the shield or the weapon, locked sheet or not, and the notice ends then.
    await expect(sheet.locator('.sheet__who'), `quem ajusta e quando o aviso some ${where}`).toHaveText(
      'Quem ajusta: o dono da ficha, guardando o escudo ou a arma. O aviso some quando um dos dois deixa de estar em uso.',
    );
    await expect(sheet).not.toContainText('o mestre, na ficha');
    await expect(sheet).not.toContainText('voltam a combinar');
    await expectScreenPasses(page, `O que mudou na arma ${where}`);
    await sheet.locator('.sheet__action').click();
    await expect(sheet).toHaveCount(0);
    if (reader === 'locked-owner') {
      await expect(page.getByText('Travada: equipar e guardar continuam valendo'), `a ficha do dono está travada ${where}`).toBeVisible();
    }
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId).catch(() => undefined);
    }
    await Promise.all([master.close(), player.close()]);
  }
}

test('a ficha com "A arma mudou." porque o mestre pôs "Duas mãos" no machado, que o dono lê com a CA de antes e de depois, passa no axe e nas conferências de layout no tema claro, no celular', { tag: ['@a11y', '@MR-025', '@MR-040', '@RN-23'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanAxeTurnedTwoHanded(browser, 'light', 390, 'owner');
});

test('a ficha com "A arma mudou." porque o mestre pôs "Duas mãos" no machado, que o dono lê com a CA de antes e de depois, passa no axe e nas conferências de layout no tema escuro, no tablet', { tag: ['@a11y', '@MR-025', '@MR-040', '@RN-23'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanAxeTurnedTwoHanded(browser, 'dark', 768, 'owner');
});

test('a ficha travada com "A arma mudou." diz ao dono, em "Ver o que mudou", que ele guarda o escudo ou a arma, no tema claro, no tablet', { tag: ['@a11y', '@MR-025', '@MR-040', '@RN-23'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanAxeTurnedTwoHanded(browser, 'light', 768, 'locked-owner');
});

test('a ficha travada com "A arma mudou." diz ao dono, em "Ver o que mudou", que ele guarda o escudo ou a arma, no tema escuro, no celular', { tag: ['@a11y', '@MR-025', '@MR-040', '@RN-23'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanAxeTurnedTwoHanded(browser, 'dark', 390, 'locked-owner');
});

test('a ficha com "A arma mudou." que o mestre lê na ficha do jogador passa no axe e nas conferências de layout no tema escuro, no desktop', { tag: ['@a11y', '@MR-025', '@MR-040', '@RN-23'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await scanAxeTurnedTwoHanded(browser, 'dark', 1280, 'master');
});
