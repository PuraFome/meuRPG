import { expect } from '@playwright/test';

import { attackCombatSquares, beginAttackCombatRPC, pensantusCasting, tableForCombat } from './combat-support';
import { test } from './diagnostics';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { callRPC, newSignedInContext, openActionTab, pensantus, viaTargetList } from './support';

const NAME = 'Elowen';
const MAGIC_MISSILE = 'Mísseis Mágicos';

// RN-31: a spell that a reaction holds waits, and its caster reads that it waits: never that the server did not answer, and never
// who may answer or that it is a reaction (RN-10).
test(
  'a magia que espera diz ao jogador que espera, nada é gasto até lá, e a resposta do mestre a faz acontecer uma vez só',
  { tag: ['@RN-31', '@PM-04', '@RN-10'] },
  async ({ browser }) => {
    test.setTimeout(240_000);
    const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
    const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
    const m = await master.newPage();
    const p = await player.newPage();
    let campaignId = '';
    try {
      await m.goto('/');
      await p.goto('/');
      const table = await tableForCombat(m, p, `Magia que espera ${Date.now()}`, true, true, { sheet: pensantusCasting, build: { ...pensantus, name: NAME } });
      campaignId = table.campaignId;
      const faces = { [NAME]: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4, Mago: 1 };
      const begun = await beginAttackCombatRPC(m, table, faces, { ...attackCombatSquares, Mago: [8, 8] }, [], ['monster:mage']);
      const mage = begun.combatants.find((c) => c.label.startsWith('Mago'))!.label;
      const slotsUsed = async () => {
        const live = await callRPC(p, 'meurpg.play.v1.PlayService/GetLiveSession', { campaignId });
        const vitals = ((await live.json()) as { vitals: { characterId: string; spellSlots?: { level: number; used?: number }[] }[] }).vitals;
        return vitals.find((v) => v.characterId === table.characterId)?.spellSlots?.find((s) => s.level === 1)?.used ?? 0;
      };
      await openSessionPage(m, campaignId);
      await openSessionPage(p, campaignId);

      const spells = await openActionTab(p, 'Magias');
      await spells.getByRole('button', { name: `Conjurar ${MAGIC_MISSILE}` }).click();
      const sheet = p.getByRole('dialog', { name: new RegExp(MAGIC_MISSILE) });
      await viaTargetList(p, sheet);
      const dart = sheet.getByRole('button', { name: 'Pôr um dardo em Goblin 1' });
      for (let i = 0; i < 3; i++) {
        await dart.click();
      }
      await sheet.getByRole('button', { name: `Conjurar ${MAGIC_MISSILE}` }).click();

      const wait = sheet.getByRole('status').filter({ hasText: 'Esperando o mestre' });
      await expect(wait).toContainText('A sua conjuração se resolve quando ele responder. Nada foi gasto até lá.');
      await expect(sheet.getByRole('alert')).toHaveCount(0);
      await expect(sheet).not.toContainText(/não respondeu|Tente de novo|Contramágica|Mago|reação/);
      await expect(sheet.getByRole('button', { name: /^Conjurar/ })).toHaveCount(0);
      expect(await slotsUsed()).toBe(0);

      // The master lets it go through for the Mago: the spell happens once, and the open sheet says the answer came.
      const card = m.getByRole('region', { name: mage });
      await card.getByRole('button', { name: 'Deixar passar' }).click();
      await expect(sheet.getByText('A resposta veio')).toBeVisible();
      const back = sheet.getByRole('button', { name: 'Voltar à sua vez' });
      await expect(back).toBeFocused();
      await expect.poll(slotsUsed).toBe(1);
      await back.click();
      await expect(sheet).toHaveCount(0);
    } finally {
      await endOpenSessionRPC(m, campaignId);
      await master.close();
      await player.close();
    }
  },
);
