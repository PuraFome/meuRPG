import { expect, type Browser, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { expectScreenPasses, sizeOf } from './a11y-support';
import { masterLog, openOrderRow, openTurn } from './combat-layout';
import {
  closeFight,
  correctionDialog,
  initiativeFight,
  LINE_AT_ONCE,
  LINE_NEXT_ROUND,
  LOG_LINE,
  NOTICE_WAITING,
  orderRow,
  toGoblinTurnOfRoundTwo,
} from './initiative-fix-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { authStatePath, openCombatLog } from './support';

/** The next write of a correction (not the dry run) reaches the server saying the master read another round, so the server
 * itself refuses it, as when the fight moved between the line and the tap. The fight stays as it was. */
async function refuseNextWrite(master: Page): Promise<void> {
  let refused = false;
  await master.route('**/meurpg.play.v1.CombatService/CorrectInitiative', async (route) => {
    const body = route.request().postDataJSON() as { dryRun?: boolean; expected?: object };
    if (refused || body.dryRun) {
      await route.continue();
      return;
    }
    refused = true;
    await route.continue({ postData: JSON.stringify({ ...body, expected: { ...body.expected, fromRound: 9 } }) });
  });
}

/** "Corrigir iniciativa" in a running fight (MR-013, #1668): the opened row, the dialog with each of its two lines, the same
 * number, one outside 1 to 99, a refused write and "Mudar a correção", the row whose correction waits, the player's notice
 * and the log's line, for the master and the player. */
async function scanInitiativeScreens(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = sizeOf(width);
  const master = await browser.newContext({ storageState: authStatePath('Mestre Teste'), colorScheme, viewport });
  const player = await browser.newContext({ storageState: authStatePath('Jogador Teste'), colorScheme, viewport });
  const m = await master.newPage();
  const p = await player.newPage();
  const where = `(${colorScheme}, ${width}px)`;
  let campaignId = '';
  try {
    await m.goto('/');
    await p.goto('/');
    const fight = await initiativeFight(m, p, `Acessibilidade iniciativa ${Date.now()}`);
    campaignId = fight.table.campaignId;
    const enc = await toGoblinTurnOfRoundTwo(m, campaignId, fight.encounter);
    await openSessionPage(m, campaignId);
    await openSessionPage(p, campaignId);
    await waitForEncounterRevision([m, p], enc);

    await openOrderRow(m, 'Pensantus');
    const row = orderRow(m, fight.pensantusId);
    const fix = row.getByRole('button', { name: 'Corrigir iniciativa de Pensantus' });
    await expect(fix).toHaveText('Corrigir iniciativa');
    await expectScreenPasses(m, `Linha aberta com Corrigir iniciativa ${where}`);

    await fix.click();
    const { dialog, field, line } = correctionDialog(m);
    await expect(line).toContainText('Pensantus já tem 9.');
    await expectScreenPasses(m, `Corrigir a iniciativa, o mesmo número ${where}`);
    await field.fill('100');
    await expect(dialog.getByText('Use um número de 1 a 99.')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Corrigir', exact: true })).toBeDisabled();
    await expectScreenPasses(m, `Corrigir a iniciativa, número fora de 1 a 99 ${where}`);
    await field.fill('11');
    await expect(line).toHaveText(LINE_AT_ONCE);
    await expect(dialog.getByRole('button', { name: 'Corrigir para 11' })).toBeVisible();
    await expectScreenPasses(m, `Corrigir a iniciativa, Vale agora ${where}`);
    await field.fill('19');
    await expect(line).toHaveText(LINE_NEXT_ROUND);
    await expect(dialog.getByRole('button', { name: 'Corrigir para 19' })).toBeVisible();
    await expectScreenPasses(m, `Corrigir a iniciativa, vale na rodada 3 ${where}`);
    await refuseNextWrite(m);
    await dialog.getByRole('button', { name: 'Corrigir para 19' }).click();
    await expect(dialog.getByRole('alert')).toContainText('O combate mudou enquanto você digitava. Nada foi corrigido');
    await expect(line).toHaveText(LINE_NEXT_ROUND);
    await expectScreenPasses(m, `Corrigir a iniciativa, a correção recusada ${where}`);
    await dialog.getByRole('button', { name: 'Corrigir para 19' }).click();
    await expect(dialog).toBeHidden();

    await expect(row.locator('app-row-later')).toContainText('19 na rodada 3');
    await expect(row.getByRole('button', { name: 'Mudar a correção da iniciativa de Pensantus' })).toBeVisible();
    await expect(row.getByRole('button', { name: 'Desistir da correção da iniciativa de Pensantus' })).toBeVisible();
    await expectScreenPasses(m, `Linha com a correção que espera ${where}`);

    await row.getByRole('button', { name: 'Mudar a correção da iniciativa de Pensantus' }).click();
    await expect(field).toHaveValue('19');
    await expect(line).toContainText('19 já espera a rodada 3.');
    await expectScreenPasses(m, `Mudar a correção ${where}`);
    await dialog.getByRole('button', { name: 'Cancelar' }).click();
    await expect(dialog).toBeHidden();

    await expect(p.getByTestId('initiative-corrected').getByRole('paragraph')).toHaveText(NOTICE_WAITING);
    await expectScreenPasses(p, `Aviso da iniciativa corrigida, jogador ${where}`);

    await openTurn(m); // on a phone the log is under "Turno", and the row left "Ordem" open
    await expect(await masterLog(m)).toContainText(LOG_LINE);
    await expectScreenPasses(m, `Registro com a iniciativa corrigida, mestre ${where}`);
    await expect(await openCombatLog(p)).toContainText(LOG_LINE);
    await expectScreenPasses(p, `Registro com a iniciativa corrigida, jogador ${where}`);
  } finally {
    await closeFight(m, campaignId, [master, player]);
  }
}

for (const [scheme, width] of [['light', 1280], ['light', 390], ['dark', 1280], ['dark', 390]] as const) {
  test(
    `a iniciativa corrigida passa no axe e nas conferências de layout no tema ${scheme === 'light' ? 'claro' : 'escuro'}, em ${width}px`,
    { tag: ['@a11y', '@MR-013'] },
    async ({ browser }) => {
      test.setTimeout(300_000);
      await scanInitiativeScreens(browser, scheme, width);
    },
  );
}
