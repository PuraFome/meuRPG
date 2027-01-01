import { type Browser, type Page, expect } from '@playwright/test';

import { shootRPC } from './a11y-riders-support';
import { expectScreenPasses, sizeOf } from './a11y-support';
import { beginAttackCombatRPC, combatRPC, getEncounterRPC, startEncounterRPC, tableForCombat, toren, torenSheet, withPushTrait } from './combat-support';
import { test } from './diagnostics';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { authStatePath, boxOf, openActionTab, viaTargetList } from './support';

// A notice goes when the page has caught up or its turn is long past (#1918).

/** Toren's two hits leave two push offers open, the master passes the turn, and both go unanswered into one notice. The
 * notice stays on the next turn and is gone on the one after. */
async function lapses(browser: Browser, colorScheme: 'light' | 'dark', width: number, lines: number): Promise<void> {
  const where = `(${colorScheme}, ${width}px)`;
  const viewport = sizeOf(width);
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `Avisos do que passou ${Date.now()}`, true, false, {
      before: withPushTrait(toren, 'Onda de Choque'),
      sheet: { weaponKeys: ['equipment:longbow'], armorKey: 'equipment:chain-mail' },
      goblinHitPoints: 60,
    });
    campaignId = table.campaignId;
    const enc = await beginAttackCombatRPC(m, table, { Toren: 20, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 3 });
    const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
    const ids = { campaignId, encounterId: enc.id, attackerId: id('Toren') };

    await openSessionPage(p, campaignId);
    await shootRPC(p, ids, id('Goblin 1'));
    await shootRPC(p, ids, id('Goblin 2'));
    await expect(p.getByTestId('hit-rider')).toHaveCount(2);

    const pass = async () => {
      const now = await getEncounterRPC(m, campaignId);
      const next = await combatRPC(m, 'EndTurn', { campaignId, encounterId: enc.id, expectedCombatantId: now.currentCombatantId });
      await waitForEncounterRevision(p, next);
    };
    const notice = p.getByTestId('rider-gone');

    await pass();
    await expect(notice).toHaveCount(1);
    await expect(notice).toContainText('A vez passou. Ficaram sem resposta: Onda de Choque em Goblin');
    await expect(notice).toContainText('e mais 1.');
    await expect(notice.getByRole('button', { name: 'Entendi' })).toHaveCount(1);
    expect(await notice.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
    // Lines of 22 px: two from 390 px up, three at 320.
    expect((await boxOf(notice.locator('p'))).height).toBeLessThanOrEqual(lines * 22 + 1);
    await expectScreenPasses(p, `Jogador, dois efeitos que ficaram sem resposta num só aviso ${where}`);

    await pass();
    await expect(notice).toContainText('sem resposta');
    await pass();
    await expect(notice).toHaveCount(0);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [scheme, width, lines] of [['light', 390, 2], ['dark', 390, 2], ['dark', 320, 3], ['light', 1280, 2]] as const) {
  test(`o que passou sem resposta fica num só aviso, e sai depois de um turno, no tema ${scheme === 'light' ? 'claro' : 'escuro'}, em ${width}px`, { tag: ['@a11y', '@MR-014', '@RN-35'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await lapses(browser, scheme, width, lines);
  });
}

/** The master passes the turn while the player's attack sheet is at the roll: the sheet goes, and the page says why. */
async function turnTakesSheet(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const where = `(${colorScheme}, ${width}px)`;
  const viewport = sizeOf(width);
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const table = await tableForCombat(m, p, `A vez levou a folha ${Date.now()}`, true, true);
    campaignId = table.campaignId;
    const enc = await beginAttackCombatRPC(m, table, { Pensantus: 20, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 3 });
    await openSessionPage(p, campaignId);
    await p.getByRole('button', { name: 'Atacar com Raio de Fogo' }).click();
    const sheet = p.getByRole('dialog', { name: 'Atacar com Raio de Fogo' });
    await viaTargetList(p, sheet);
    await sheet.locator('label', { hasText: 'Goblin 1' }).click();
    await expect(sheet.getByRole('button', { name: 'Rolar no app' })).toBeVisible();

    const next = await combatRPC(m, 'EndTurn', { campaignId, encounterId: enc.id, expectedCombatantId: enc.currentCombatantId });
    await waitForEncounterRevision(p, next);
    await expect(sheet).toHaveCount(0);
    const notice = p.getByTestId('reaction-closed');
    await expect(notice).toContainText('A vez passou.');
    await expectScreenPasses(p, `Jogador, a vez passou e a folha fechou ${where}`);
    await notice.getByRole('button', { name: 'Entendi' }).click();
    await expect(notice).toHaveCount(0);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

for (const [scheme, width] of [['light', 390], ['dark', 390], ['light', 1280], ['dark', 1280]] as const) {
  test(`a página diz que a vez passou quando a folha fecha sozinha, no tema ${scheme === 'light' ? 'claro' : 'escuro'}, em ${width}px`, { tag: ['@a11y', '@MR-014'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    await turnTakesSheet(browser, scheme, width);
  });
}

const alreadyRolled = (page: Page) => page.getByRole('alert').filter({ hasText: 'Sua iniciativa já foi rolada.' });

/** One player with two tabs: the first tab's roll arrives after the second tab's, is refused, and the refusal leaves
 * when the fight begins. */
async function lateRefusal(browser: Browser): Promise<void> {
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste') });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste') });
  const m = await master.newPage();
  const first = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await first.goto('/');
    const table = await tableForCombat(m, first, `Recusa que passou ${Date.now()}`);
    campaignId = table.campaignId;
    const enc = await startEncounterRPC(m, table, [{ characterId: table.goblinId, count: 1, hidden: false }]);
    const second = await player.newPage();
    await openSessionPage(first, campaignId);
    await openSessionPage(second, campaignId);

    // The first tab's roll is held on its way until the second tab's has been made.
    const call = '**/*CombatService/SubmitInitiative';
    let release!: () => void;
    const held = new Promise<void>((resolve) => (release = resolve));
    await first.route(call, async (route) => {
      await held;
      await route.continue();
    });
    try {
      await first.getByRole('button', { name: 'Rolar no app' }).click();
      await second.getByRole('button', { name: 'Rolar no app' }).click();
      await expect(second.getByText('Esperando o mestre começar o combate')).toBeVisible();
    } finally {
      release();
    }
    await expect(alreadyRolled(first)).toHaveCount(1);

    await combatRPC(m, 'BeginCombat', { campaignId, encounterId: enc.id });
    await expect(alreadyRolled(first)).toHaveCount(0);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

test('a recusa numa tela que outra já passou à frente sai quando o turno muda', { tag: ['@MR-013', '@RN-19'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await lateRefusal(browser);
});

/** One player with two tabs on Toren's turn: the first tab's "Desengajar" arrives after the second tab's and is refused, and
 * the refusal leaves when the first tab's next action succeeds, in the same turn. */
async function refusalThenSuccess(browser: Browser): Promise<void> {
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste') });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste') });
  const m = await master.newPage();
  const first = await player.newPage();
  let campaignId = '';
  try {
    await m.goto('/');
    await first.goto('/');
    const table = await tableForCombat(m, first, `Recusa antes do acerto ${Date.now()}`, true, false, {
      before: async () => toren,
      sheet: torenSheet,
    });
    campaignId = table.campaignId;
    await beginAttackCombatRPC(m, table, { Toren: 20, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 3 });
    const second = await player.newPage();
    await openSessionPage(first, campaignId);
    await openSessionPage(second, campaignId);
    await openActionTab(first, 'Outras');
    await openActionTab(second, 'Outras');

    const call = '**/*CombatService/TakeAction';
    let release!: () => void;
    const held = new Promise<void>((resolve) => (release = resolve));
    await first.route(call, async (route) => {
      await held;
      await route.continue();
    });
    try {
      await first.getByRole('button', { name: 'Desengajar' }).click();
      const taken = second.waitForResponse((r) => r.url().includes('CombatService/TakeAction'));
      await second.getByRole('button', { name: 'Desengajar' }).click();
      await taken;
    } finally {
      release();
    }
    const refusal = first.getByRole('alert').filter({ hasText: 'Sua ação já foi usada neste turno.' });
    await expect(refusal).toHaveCount(1);
    await first.unroute(call);

    await openActionTab(first, 'Guerreiro');
    await first.getByRole('button', { name: 'Usar Surto de Ação' }).click();
    await expect(first.getByText('Surto de Ação: você tem outra ação.')).toBeVisible();
    await expect(refusal).toHaveCount(0);
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await master.close();
    await player.close();
  }
}

test('a recusa sai quando a ação seguinte dá certo, no mesmo turno', { tag: ['@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  await refusalThenSuccess(browser);
});
