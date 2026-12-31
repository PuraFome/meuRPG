import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { getEncounterRPC } from './combat-support';
import { openOrderRow } from './combat-layout';
import {
  closeFight,
  correctionDialog,
  finishRound,
  initiativeFight,
  LINE_NEXT_ROUND,
  NOTICE_WAITING,
  onTurn,
  orderRow,
  takeTurn,
  toGoblinTurnOfRoundTwo,
} from './initiative-fix-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { newSignedInContext } from './support';

// "Corrigir iniciativa" in a running fight (#1668, MR-013, RN-19): a total that would take a combatant across the turn
// waits for the next round, so nobody acts twice or loses a turn.

test(
  'o mestre corrige a iniciativa de Pensantus para 19 na rodada 2: vale na rodada 3, e cada um age uma vez em cada rodada',
  { tag: ['@MR-013', '@RN-19'] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
    const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
    const m = await master.newPage();
    const p = await player.newPage();
    let campaignId = '';
    try {
      await m.goto('/');
      await p.goto('/');
      const fight = await initiativeFight(m, p, `Corrigir iniciativa ${Date.now()}`);
      campaignId = fight.table.campaignId;

      // Round 2: the Capitão has acted, Goblin 1 is on turn and Pensantus still has to act.
      const firstRound: string[] = [];
      let enc = await finishRound(m, campaignId, fight.encounter, firstRound);
      expect(firstRound).toEqual(['Capitão Goblin', 'Goblin 1', 'Pensantus', 'Goblin 2']);
      const secondRound: string[] = [];
      enc = await takeTurn(m, campaignId, enc, secondRound);
      await openSessionPage(m, campaignId);
      await openSessionPage(p, campaignId);
      await waitForEncounterRevision([m, p], enc);

      await openOrderRow(m, 'Pensantus');
      const row = orderRow(m, fight.pensantusId);
      await row.getByRole('button', { name: 'Corrigir iniciativa de Pensantus' }).click();
      const { dialog, field, line } = correctionDialog(m);
      await expect(dialog.getByText('Agora: 1d20 (6) + 3 = 9')).toBeVisible();
      await field.fill('19');
      await expect(line).toHaveText(LINE_NEXT_ROUND);
      await dialog.getByRole('button', { name: 'Corrigir para 19' }).click();
      await expect(dialog).toBeHidden();

      await expect(row.locator('app-row-later')).toContainText('19 na rodada 3');
      await expect(row.getByRole('button', { name: 'Mudar a correção da iniciativa de Pensantus' })).toBeVisible();
      await expect(row.getByRole('button', { name: 'Desistir da correção da iniciativa de Pensantus' })).toBeVisible();
      const notice = p.getByTestId('initiative-corrected').getByRole('paragraph');
      await expect(notice).toHaveText(NOTICE_WAITING);

      // The turn did not move with the correction, and the rest of round 2 keeps the old order.
      enc = await getEncounterRPC(m, campaignId);
      expect([enc.round, onTurn(enc)]).toEqual([2, 'Goblin 1']);
      enc = await finishRound(m, campaignId, enc, secondRound);
      expect(secondRound).toEqual(['Capitão Goblin', 'Goblin 1', 'Pensantus', 'Goblin 2']);

      // Round 3 starts in the new order.
      await waitForEncounterRevision([m, p], enc);
      await expect(row.locator('app-row-later')).toHaveCount(0);
      await expect(notice).toHaveText('O mestre corrigiu sua iniciativa para 19. Você age nesta rodada.');
      const thirdRound: string[] = [];
      enc = await finishRound(m, campaignId, enc, thirdRound);
      expect(thirdRound).toEqual(['Capitão Goblin', 'Pensantus', 'Goblin 1', 'Goblin 2']);
      expect([enc.round, onTurn(enc)]).toEqual([4, 'Capitão Goblin']);
    } finally {
      await closeFight(m, campaignId, [master, player]);
    }
  },
);

test(
  'no último turno da rodada 2, o "Em seguida" do mestre já conta a correção que espera: é quem tem a vez depois de "Próximo turno"',
  { tag: ['@MR-013', '@RN-19'] },
  async ({ browser }) => {
    test.setTimeout(180_000);
    const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
    const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
    const m = await master.newPage();
    const p = await player.newPage();
    let campaignId = '';
    try {
      await m.goto('/');
      await p.goto('/');
      const fight = await initiativeFight(m, p, `Iniciativa, último turno ${Date.now()}`);
      campaignId = fight.table.campaignId;

      // Round 2, before Pensantus's own turn: 30 would take it from him, so it waits, to put him before the Capitão's 21.
      let enc = await toGoblinTurnOfRoundTwo(m, campaignId, fight.encounter);
      await openSessionPage(m, campaignId);
      await openSessionPage(p, campaignId);
      await waitForEncounterRevision([m, p], enc);
      await openOrderRow(m, 'Pensantus');
      await orderRow(m, fight.pensantusId).getByRole('button', { name: 'Corrigir iniciativa de Pensantus' }).click();
      const { dialog, field, line } = correctionDialog(m);
      await field.fill('30');
      await expect(line).toContainText('Vale a partir da rodada 3.');
      await dialog.getByRole('button', { name: 'Corrigir para 30' }).click();
      await expect(dialog).toBeHidden();

      // Round 2's last turn: the Capitão is first in the order in force, and Pensantus in round 3's.
      enc = await takeTurn(m, campaignId, await getEncounterRPC(m, campaignId), []);
      enc = await takeTurn(m, campaignId, enc, []);
      expect([enc.round, onTurn(enc)]).toEqual([2, 'Goblin 2']);
      await waitForEncounterRevision([m, p], enc);
      const bar = m.getByRole('region', { name: 'Combate', exact: true });
      await expect(bar.getByText('Em seguida: Pensantus', { exact: true })).toBeVisible();
      await expect(p.getByText('Você é o próximo: depois dele, Pensantus.')).toBeVisible();

      await m.getByRole('button', { name: 'Próximo turno' }).click();
      await expect(p.getByRole('heading', { name: 'Sua vez, Pensantus' })).toBeVisible();
      enc = await getEncounterRPC(m, campaignId);
      expect([enc.round, onTurn(enc)]).toEqual([3, 'Pensantus']);
    } finally {
      await closeFight(m, campaignId, [master, player]);
    }
  },
);
