import { expect, type Browser, type Page } from '@playwright/test';
import { expectWordsByButton, sizeOf } from './a11y-support';
import { openOrderRow } from './combat-layout';
import { combatRPC, passTurnsTo, pensantusAttacks, startEncounterRPC, tableForCombat, toren, torenSheet } from './combat-support';
import { test } from './diagnostics';
import { endOpenSessionRPC, openSessionPage, showMapTool } from './live-session-support';
import { authStatePath, callRPC, characterRpcBody, createCharacterRPC, pensantus } from './support';
import { trapRPC } from './trap-support';

// The master takes hit points of somebody who concentrates (#1627): each state of the line under "Dano/Cura" and under a trap's
// damage; and a trap's damage on somebody who resists it (#1166). The accessibility rows scan each state and the screenshot
// spec shoots it, through the same steps.

export type Scheme = 'light' | 'dark';
/** Called at each state: the page, what is on it, and the short name of its screenshot. */
export type Visit = (page: Page, what: string, shot: string) => Promise<void>;

/** Where the player's page says their hit points on their own turn (the card under 1024 px, the order column from 1280 px; between the two neither says them), and what it says now. */
async function ownHitPoints(p: Page) {
  const line = p.locator('app-own-numbers, app-order-column li.row').filter({ hasText: /\d+ de \d+ PV|PV \d+ de \d+/ }).first();
  await expect(line).toBeVisible();
  const [, current, max] = /(\d+) de (\d+)/.exec(await line.innerText())!;
  return { line, current: Number(current), max: Number(max) };
}

export async function concentrationInCombat(browser: Browser, colorScheme: Scheme, width: number, visit: Visit): Promise<void> {
  test.setTimeout(180_000);
  const viewport = sizeOf(width);
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `Acessibilidade concentração ${Date.now()}`, true, true);
    campaignId = table.campaignId;
    const body = characterRpcBody('ENEMY', { ...pensantus, name: 'Goblin Mago' }) as { sheet: { full: object } };
    body.sheet.full = { ...body.sheet.full, ...pensantusAttacks };
    const made = await createCharacterRPC(m, campaignId, body);
    expect(made.ok(), await made.text()).toBeTruthy();
    const mageId = (await made.json()).character.id as string;

    let enc = await startEncounterRPC(m, table, [{ characterId: mageId, count: 1, hidden: false }]);
    for (const c of enc.combatants) {
      enc = await combatRPC(m, 'SubmitInitiative', { campaignId, encounterId: enc.id, combatantId: c.id, d20Face: c.label === 'Goblin Mago' ? 20 : 2 });
    }
    const mage = enc.combatants.find((c) => c.label === 'Goblin Mago')!.id;
    await combatRPC(m, 'MoveCombatant', { campaignId, encounterId: enc.id, combatantId: mage, col: 11, row: 5 });
    enc = await combatRPC(m, 'BeginCombat', { campaignId, encounterId: enc.id });
    const castWeb = async (page: Page, casterId: string, col: number) => {
      const cast = await callRPC(page, 'meurpg.play.v1.CombatService/CastSpell', {
        campaignId,
        encounterId: enc.id,
        casterId,
        spellKey: 'spell:web',
        slot: { level: 2 },
        targets: [],
        origin: { col, row: 2 },
        idempotencyKey: crypto.randomUUID(),
      });
      expect(cast.ok(), await cast.text()).toBeTruthy();
    };
    await castWeb(m, mage, 14);
    enc = await passTurnsTo(m, campaignId, 'Pensantus');
    await castWeb(p, enc.combatants.find((c) => c.label === 'Pensantus')!.id, 3);

    await openSessionPage(m, campaignId);
    await openSessionPage(p, campaignId);
    const own = await ownHitPoints(p);
    await openOrderRow(m, 'Pensantus');
    await m.getByRole('button', { name: 'Dano/Cura: Pensantus' }).click();
    // A damage there opens the save by itself; the line that offers it is the one of "Ajustar", which that sheet opens.
    await m.getByRole('dialog', { name: /Dano ou cura em Pensantus/ }).getByRole('button', { name: 'Ajustar Pensantus' }).click();
    const sheet = m.getByRole('dialog', { name: /Ajustar Pensantus/ });
    await sheet.getByRole('button', { name: 'Tirar 5 PV' }).click();
    await sheet.getByRole('button', { name: 'Salvar ajuste' }).click();
    await expect(sheet.getByRole('status')).toContainText('Pensantus se concentra em Teia.');
    await expect(sheet.getByRole('heading', { name: 'Ajustar Pensantus' })).toBeFocused();
    await expect(own.line).toContainText(new RegExp(`\\b${own.current - 5} de ${own.max}(?!\\d)`));
    const ask = sheet.getByRole('button', { name: 'Pedir o teste' });
    expect((await ask.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    if (width < 768) {
      await expectWordsByButton(sheet.locator('app-concentration-line'));
    }
    await visit(m, 'Ajuste salvo, a linha da concentração', 'ajuste-linha');

    const askRoute = '**/meurpg.play.v1.CombatService/AskConcentrationSave';
    await m.route(askRoute, (route) => route.fulfill({ status: 503 }));
    await ask.click();
    await expect(sheet.getByRole('alert')).toContainText('o servidor não respondeu');
    await visit(m, 'Ajuste salvo, o pedido recusado', 'ajuste-recusado');
    await m.unroute(askRoute);
    await ask.click();
    await expect(sheet.getByText('Teste pedido a Pensantus.')).toBeVisible();
    await visit(m, 'Ajuste salvo, o teste pedido', 'ajuste-pedido');
    await sheet.getByRole('button', { name: 'Fechar', exact: true }).click();
    await expect(sheet).toHaveCount(0);
    const row = m.locator('app-order-list li.row').filter({ hasText: 'Pensantus' });
    await expect(row).toContainText(`${own.current - 5}/${own.max}`);

    await openOrderRow(m, 'Goblin Mago');
    await m.getByRole('button', { name: 'Dano/Cura: Goblin Mago' }).click();
    const npc = m.getByRole('dialog', { name: /Dano ou cura em Goblin Mago/ });
    await npc.getByRole('button', { name: 'Somar 5' }).click();
    await npc.getByRole('button', { name: 'Salvar ajuste' }).click();
    await expect(npc.getByRole('status')).toContainText('Goblin Mago se concentra em Teia.');
    await visit(m, 'Dano/Cura salvo, a criatura se concentra', 'criatura-linha');
    await npc.getByRole('button', { name: 'Rolar o teste' }).click();
    await expect(npc.getByRole('status')).toContainText(/Goblin Mago rolou \d+ contra CD 10: (manteve|perdeu) a concentração em Teia\./);
    await visit(m, 'Dano/Cura salvo, o teste rolado', 'criatura-rolado');
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

export async function concentrationOutside(browser: Browser, colorScheme: Scheme, width: number, visit: Visit): Promise<void> {
  test.setTimeout(180_000);
  const viewport = { width, height: width >= 768 ? 900 : 844 };
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const sheetKeys = {
      ...pensantusAttacks,
      knownSpellKeys: [...pensantusAttacks.knownSpellKeys, 'spell:detect-magic'],
      preparedSpellKeys: [...pensantusAttacks.preparedSpellKeys, 'spell:detect-magic'],
    };
    const table = await tableForCombat(m, p, `Acessibilidade concentração fora ${Date.now()}`, true, true, { sheet: sheetKeys });
    campaignId = table.campaignId;
    const concentrate = async () => {
      const cast = await callRPC(p, 'meurpg.play.v1.CastingService/CastSpellOutsideCombat', {
        campaignId,
        casterCharacterId: table.characterId,
        spellKey: 'spell:detect-magic',
        slot: { level: 1 },
        targetIds: [],
        idempotencyKey: crypto.randomUUID(),
      });
      expect(cast.ok(), await cast.text()).toBeTruthy();
    };
    await concentrate();

    await openSessionPage(m, campaignId, 'grupo');
    await m.getByRole('button', { name: 'Ajustar Pensantus' }).click();
    const sheet = m.getByRole('dialog', { name: /Ajustar Pensantus/ });
    await sheet.getByRole('button', { name: 'Tirar 5 PV' }).click();
    await sheet.getByRole('button', { name: 'Salvar ajuste' }).click();
    await expect(sheet.getByRole('status')).toContainText('Pensantus se concentra em Detectar Magia.');
    if (width < 768) {
      await expectWordsByButton(sheet.locator('app-concentration-line'));
    }
    await visit(m, 'Ajuste salvo fora do combate', 'fora-linha');
    await sheet.getByRole('button', { name: 'Perdeu a concentração' }).click();
    await expect(sheet.getByRole('status')).toContainText('Pensantus perdeu a concentração em Detectar Magia.');
    await visit(m, 'Ajuste salvo, a concentração perdida', 'fora-perdida');
    await sheet.getByRole('button', { name: 'Fechar', exact: true }).click();

    await concentrate();
    const pointId = await trapRPC(m, table, 'Fosso escondido', 6, 7, { noticeDc: 30, damage: '3' });
    const fired = await callRPC(m, 'meurpg.play.v1.PlayService/FireTrap', {
      campaignId,
      mapId: table.mapId,
      pointId,
      targetIds: [table.characterId],
      idempotencyKey: crypto.randomUUID(),
    });
    expect(fired.ok(), await fired.text()).toBeTruthy();
    await openSessionPage(m, campaignId);
    await showMapTool(m, 'Armadilhas');
    const panel = m.getByRole('region', { name: 'Armadilhas do mapa' });
    await panel.getByRole('button', { name: /Aplicar \d+ de dano/ }).click();
    await expect(panel).toContainText('Pensantus se concentra em Detectar Magia.');
    await visit(m, 'Dano de armadilha aplicado, a linha da concentração', 'armadilha-linha');
    await panel.getByRole('button', { name: 'Perdeu a concentração' }).click();
    await expect(panel).toContainText('Pensantus perdeu a concentração em Detectar Magia.');
    await visit(m, 'Dano de armadilha, a concentração perdida', 'armadilha-perdida');
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

/** A tiefling's trap card: 9 fire waiting, the line of the resistance, and 4 to apply (#1166). */
export async function trapResistanceOutside(browser: Browser, colorScheme: Scheme, width: number, visit: Visit): Promise<void> {
  test.setTimeout(120_000);
  const viewport = sizeOf(width);
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `Acessibilidade resistência ${Date.now()}`, true, true, {
      build: { ...toren, raceKey: 'race:tiefling', race: 'Tiefling' },
      sheet: torenSheet,
    });
    campaignId = table.campaignId;
    const pointId = await trapRPC(m, table, 'Fosso em chamas', 6, 7, { noticeDc: 30, damage: '9', damageTypeKey: 'damage-type:fire' });
    const fired = await callRPC(m, 'meurpg.play.v1.PlayService/FireTrap', {
      campaignId,
      mapId: table.mapId,
      pointId,
      targetIds: [table.characterId],
      idempotencyKey: crypto.randomUUID(),
    });
    expect(fired.ok(), await fired.text()).toBeTruthy();

    await openSessionPage(m, campaignId);
    await showMapTool(m, 'Armadilhas');
    const panel = m.getByRole('region', { name: 'Armadilhas do mapa' });
    await expect(panel).toContainText(/Resistência a fogo.*9 → 4/);
    await expect(panel).toContainText('Dano depois dos ajustes: 4');
    await expect(panel.getByRole('textbox', { name: 'Dano de fogo a aplicar' })).toHaveValue('4');
    await expect(panel.getByRole('button', { name: 'Aplicar 4 de dano' })).toBeVisible();
    await visit(m, 'Dano de armadilha com resistência', 'armadilha-resistencia');
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}
