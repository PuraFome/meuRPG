import { expect, type Browser, type Page } from '@playwright/test';

import { expectScreenPasses, sizeOf } from './a11y-support';
import { beginAttackCombatRPC, brisa, brisaSheet, tableForCombat, toren, withPushTrait } from './combat-support';
import { typeD20 } from './contests-support';
import { createEntryRPC, spellBody } from './content-support';
import { featShotScale } from './feat-options-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { pickRadio } from './move-support';
import { authStatePath, callRPC, openActionTab, pensantus, viaTargetList } from './support';
import { beginTheatreRPC, secondPlayer, startTheatreRPC } from './theatre-support';

// The states of the hit's cards (#869) and of the second creature of a weapon cantrip (#868) that take more than one
// hit or a fight without a map, each scanned once on the player's page.

/** A hit of Toren's longbow on `targetId` with a natural 20 and its damage rolled, through the API. */
export async function shootRPC(player: Page, ids: { campaignId: string; encounterId: string; attackerId: string }, targetId: string): Promise<void> {
  const swing = await callRPC(player, 'meurpg.play.v1.CombatService/RollAttack', {
    ...ids, attackKey: 'equipment:longbow', targetId, idempotencyKey: crypto.randomUUID(), d20Face: 20,
  });
  expect(swing.ok(), await swing.text()).toBeTruthy();
  const rolled = await callRPC(player, 'meurpg.play.v1.CombatService/RollDamage', {
    campaignId: ids.campaignId, encounterId: ids.encounterId, pendingDamageId: ((await swing.json()).pendingDamage as { id: string }).id,
    idempotencyKey: crypto.randomUUID(), rollInApp: true,
  });
  expect(rolled.ok(), await rolled.text()).toBeTruthy();
}

/** The table's cantrip "Lâmina de Brasa": a melee weapon's attack whose fire also hurts a second creature, and with
 * `hitDice` adds to the hit. Answers its key. */
export async function emberBladeRPC(page: Page, campaignId: string, hitDice: boolean): Promise<string> {
  const second = { damage: { damageTypeKey: 'damage-type:fire', dice: '1d8', addsModifier: true }, withinFt: 5 };
  return createEntryRPC(page, campaignId, 'tableSpell', spellBody('Lâmina de Brasa', {
    level: 0,
    range: { kind: 'SPELL_RANGE_KIND_TOUCH' },
    attack: '',
    damage: [],
    descPt: ['A lâmina acende e a chama salta para o lado.'],
    weaponAttack: hitDice ? { hit: { damageTypeKey: 'damage-type:fire', dice: '1d8' }, second } : { second },
  }));
}

/** Boards nc-02 cards 4, 8 and 9: the attack's last step says what is left to decide, a second hit before the answer
 * leaves two cards, and two hits on one target say which is which (Surto de Ação gives the third attack). */
export async function scanTwoHitCards(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = sizeOf(width);
  const where = `(${colorScheme}, ${width}px)`;
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport, ...featShotScale });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport, ...featShotScale });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `Acessibilidade dois acertos ${Date.now()}`, true, false, {
      before: withPushTrait(toren, 'Onda de Choque'),
      sheet: { weaponKeys: ['equipment:longbow'], armorKey: 'equipment:chain-mail' },
      goblinHitPoints: 60,
    });
    campaignId = table.campaignId;
    const enc = await beginAttackCombatRPC(m, table, { Toren: 20, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 3 });
    const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
    const ids = { campaignId, encounterId: enc.id, attackerId: id('Toren') };

    await openSessionPage(p, campaignId);
    await p.getByRole('button', { name: 'Atacar com Arco longo', exact: true }).click();
    const sheet = p.getByRole('dialog');
    await viaTargetList(p, sheet);
    await sheet.locator('label', { hasText: 'Goblin 1' }).click();
    await typeD20(sheet, 20);
    await sheet.getByRole('button', { name: /^Rolar \d+d\d+ no app$/ }).click();
    await expect(sheet.getByTestId('rider-left')).toContainText('Falta decidir: Onda de Choque.');
    await expectScreenPasses(p, `Ficha de ataque, o efeito que falta decidir ${where}`);
    await sheet.getByRole('button', { name: 'Voltar à sua vez' }).click();

    const cards = p.getByTestId('hit-rider');
    await expect(cards).toHaveCount(1);
    await shootRPC(p, ids, id('Goblin 2'));
    await expect(cards).toHaveCount(2);
    await expect(p.getByRole('group', { name: 'Onda de Choque em Goblin 2', exact: true })).toBeVisible();
    await expectScreenPasses(p, `Dois cartões de empurrão à espera, um para cada alvo ${where}`);

    await openActionTab(p, 'Guerreiro');
    await p.getByRole('button', { name: 'Usar Surto de Ação' }).click();
    await expect(p.getByText('Surto de Ação: você tem outra ação.')).toBeVisible();
    await shootRPC(p, ids, id('Goblin 1'));
    await expect(cards).toHaveCount(3);
    await expect(p.getByRole('group', { name: 'Onda de Choque em Goblin 1, 1º acerto' })).toBeVisible();
    await expect(p.getByRole('group', { name: 'Onda de Choque em Goblin 1, 2º acerto' })).toBeVisible();
    await expectScreenPasses(p, `Dois cartões do mesmo alvo, cada um com o seu acerto ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

/** A fight without a map (boards nc-03 cards 2, 3, 7 and 8, nc-02 card 7): Pensantus' cantrip with a dagger rolls a
 * critical, the second creature is another player's Brisa, the dice are typed, her damage waits for the master, and the
 * push of the hit leaves the place to him. */
export async function scanNoMapCantrip(browser: Browser, colorScheme: 'light' | 'dark', viewport: { width: number; height: number }): Promise<void> {
  const where = `(${colorScheme}, ${viewport.width}x${viewport.height})`;
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport, ...featShotScale });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport, ...featShotScale });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  let closeSecond = async (): Promise<void> => {};
  try {
    await m.goto('/');
    await p.goto('/');
    const sheetFields: Record<string, unknown> = { weaponKeys: ['equipment:dagger'] };
    const table = await tableForCombat(m, p, `Acessibilidade sem mapa ${Date.now()}`, true, false, {
      sheet: sheetFields,
      goblinHitPoints: 60,
      before: async (id, page) => {
        const key = await emberBladeRPC(page, id, true);
        sheetFields.cantripKeys = [key];
        return withPushTrait(pensantus, 'Onda de Choque')(id, page);
      },
    });
    campaignId = table.campaignId;
    closeSecond = (await secondPlayer(browser, m, campaignId, brisa, brisaSheet)).close;
    const setup = await startTheatreRPC(m, table, [
      { characterId: table.captainId, count: 1, hidden: false },
      { characterId: table.goblinId, count: 2, hidden: false },
    ]);
    await beginTheatreRPC(m, table, setup, { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4, Brisa: 2 });

    await openSessionPage(p, campaignId);
    await p.getByRole('button', { name: 'Atacar com Lâmina de Brasa com Adaga' }).click();
    const sheet = p.getByRole('dialog');
    await viaTargetList(p, sheet);
    await sheet.locator('label', { hasText: 'Goblin 1' }).click();
    await typeD20(sheet, 20);
    const question = sheet.getByRole('radiogroup', { name: /^Quem mais é atingido\? O mestre decide quem está a 1,5\sm de Goblin 1\./ });
    await expect(question).toContainText('o crítico não dobra');
    await expect(sheet.getByText('Escolha uma criatura ou “Ninguém”.')).toBeVisible();
    await expectScreenPasses(p, `Ficha de ataque, a segunda criatura num acerto crítico sem mapa ${where}`);

    await pickRadio(question, 'Brisa');
    await sheet.getByRole('button', { name: 'Digitar o resultado' }).click();
    await expect(sheet.getByLabel(/Lâmina de Brasa em Brisa: 1d8/)).toBeVisible();
    const fields = sheet.locator('input.type__field');
    await expect(fields).toHaveCount(3);
    await fields.nth(0).fill('5');
    await fields.nth(1).fill('9');
    await fields.nth(2).fill('6');
    const apply = sheet.getByRole('button', { name: /^Aplicar \d+ de dano$/ });
    await expect(apply).toBeEnabled();
    await expectScreenPasses(p, `Ficha de ataque, os dados digitados com o da segunda criatura ${where}`);

    await apply.click();
    await expect(sheet.getByText('O dano em Brisa espera o mestre.')).toBeVisible();
    await expectScreenPasses(p, `Ficha de ataque, o dano da segunda criatura que espera o mestre ${where}`);
    await sheet.getByRole('button', { name: 'Voltar à sua vez' }).click();

    const card = p.getByTestId('hit-rider');
    await expect(card).toContainText('O combate não tem mapa: o mestre posiciona a criatura.');
    await expect(card.getByRole('button', { name: 'Empurrar', exact: true })).toBeEnabled();
    await expect(card.getByRole('radiogroup')).toHaveCount(0);
    await expectScreenPasses(p, `O cartão do empurrão num combate sem mapa, na página do jogador ${where}`);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await closeSecond();
    await master.close();
    await player.close();
  }
}
