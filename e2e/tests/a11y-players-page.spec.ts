import { expect, type Browser } from '@playwright/test';
import { test } from './diagnostics';

import { expectScreenPasses } from './a11y-support';
import { passTurnsTo, passTurnsToAndWait } from './combat-support';
import { openSessionPage, openSheetTab } from './live-session-support';
import { askedTable, beamsTable, blockOf, closeQuestion, fireBeam, goblinHits, nav, stripOf, vexHitsGoblin, vexTable } from './players-page-support';

// The player's own page in a fight (#1920): each state of the pill, the strip, the card's block and the turn's bar.

type Scheme = 'light' | 'dark';

async function scanTurnAndHit(browser: Browser, colorScheme: Scheme, width: number): Promise<void> {
  const where = `(${colorScheme}, ${width}px)`;
  const phone = width < 768;
  const t = await vexTable(browser, 'Acessibilidade página do jogador', { colorScheme, playerWidth: width });
  const p = t.p;
  try {
    // The 8 s of a hit run on the page's clock.
    await p.clock.install();
    await openSessionPage(p, t.campaignId);
    await expect(blockOf(p)).toContainText('PV 24 de 24');
    await expectScreenPasses(p, `O cartão fora da vez, sem golpe ${where}`);
    await goblinHits(t);
    await expect(blockOf(p)).toContainText('acertou você');
    await expectScreenPasses(p, `O cartão fora da vez, com golpe ${where}`);
    if (phone) {
      await openSheetTab(p);
      await expect(stripOf(p)).toContainText('acertou você');
      await expectScreenPasses(p, `A faixa de um golpe ${where}`);
    }
    await p.clock.runFor(9_000);
    await passTurnsToAndWait(t.m, t.campaignId, 'Vex', p);
    if (phone) {
      await expect(stripOf(p)).toContainText('Sua vez, Vex');
      await expectScreenPasses(p, `A faixa da vez e a aba "Combate" ${where}`);
    } else {
      await expect(p.getByRole('tab', { name: 'Ações, sua vez' })).toBeVisible();
      await expectScreenPasses(p, `A aba "Ações" na vez ${where}`);
      // A new round gives Goblin 1 its reaction back.
      await passTurnsToAndWait(t.m, t.campaignId, 'Goblin 2', p);
      await passTurnsToAndWait(t.m, t.campaignId, 'Vex', p);
      await goblinHits(t);
      await expect(p.getByRole('region', { name: 'Vez no combate' })).toContainText('acertou você');
      await expectScreenPasses(p, `A barra da vez com golpe ${where}`);
    }
  } finally {
    await t.done().catch(() => undefined);
  }
}

async function scanQuestion(browser: Browser, colorScheme: Scheme, width: number): Promise<void> {
  const where = `(${colorScheme}, ${width}px)`;
  const t = await askedTable(browser, 'Acessibilidade pergunta', { colorScheme, playerWidth: width });
  try {
    await closeQuestion(t.p, t.campaignId);
    if (width < 768) {
      await expect(nav(t.p).getByRole('button', { name: 'Combate, espera você' })).toBeVisible();
      await openSheetTab(t.p);
      await expect(stripOf(t.p)).toContainText('Tirou 1');
    } else {
      await expect(t.p.getByRole('tab', { name: 'Ações, espera você' })).toBeVisible();
    }
    await expectScreenPasses(t.p, `Uma pergunta que espera o jogador ${where}`);
  } finally {
    await t.done().catch(() => undefined);
  }
}

async function scanHold(browser: Browser, colorScheme: Scheme, width: number): Promise<void> {
  const t = await vexTable(browser, 'Acessibilidade motivo', { colorScheme, playerWidth: width });
  try {
    await passTurnsTo(t.m, t.campaignId, 'Vex');
    await vexHitsGoblin(t);
    await openSessionPage(t.p, t.campaignId);
    await expect(t.p.getByRole('button', { name: 'Rolar o dano' })).toBeVisible();
    await expectScreenPasses(t.p, `O motivo junto de "Encerrar turno" (${colorScheme}, ${width}px)`);
  } finally {
    await t.done().catch(() => undefined);
  }
}

async function scanDecide(browser: Browser, colorScheme: Scheme, width: number): Promise<void> {
  const t = await beamsTable(browser, 'Acessibilidade empurrão', { colorScheme, playerWidth: width });
  try {
    await openSessionPage(t.p, t.campaignId);
    await fireBeam(t.p, 19);
    await t.p.getByRole('button', { name: 'Encerrar turno' }).click();
    await expect(t.p.getByRole('alertdialog')).toContainText('Falta decidir');
    await expectScreenPasses(t.p, `A pergunta que diz o que falta decidir (${colorScheme}, ${width}px)`);
  } finally {
    await t.done().catch(() => undefined);
  }
}

for (const [scheme, theme] of [['light', 'claro'], ['dark', 'escuro']] as const) {
  for (const width of [390, 1280]) {
    test(`a vez e o golpe na página do jogador passam no axe e nas conferências de layout no tema ${theme}, em ${width}px`, { tag: ['@a11y', '@MR-014', '@RN-02'] }, async ({ browser }) => {
      test.setTimeout(240_000);
      await scanTurnAndHit(browser, scheme, width);
    });
    test(`a pergunta que espera o jogador passa no axe e nas conferências de layout no tema ${theme}, em ${width}px`, { tag: ['@a11y', '@MR-014', '@RN-35'] }, async ({ browser }) => {
      test.setTimeout(240_000);
      await scanQuestion(browser, scheme, width);
    });
    test(`o motivo junto de "Encerrar turno" passa no axe e nas conferências de layout no tema ${theme}, em ${width}px`, { tag: ['@a11y', '@MR-014', '@RN-02'] }, async ({ browser }) => {
      test.setTimeout(240_000);
      await scanHold(browser, scheme, width);
    });
    test(`a pergunta que diz o que falta decidir passa no axe e nas conferências de layout no tema ${theme}, em ${width}px`, { tag: ['@a11y', '@MR-014', '@RN-02'] }, async ({ browser }) => {
      test.setTimeout(240_000);
      await scanDecide(browser, scheme, width);
    });
  }
}
