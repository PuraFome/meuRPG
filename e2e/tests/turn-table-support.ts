import { expect, type Browser } from '@playwright/test';

import { beginAttackCombatRPC, tableForCombat } from './combat-support';
import { newSignedInContext } from './support';

/** A master and a player with physical dice, in a combat with everyone in plain sight; the faces set who starts, `at` where they stand. */
export async function turnTable(browser: Browser, name: string, faces: Record<string, number>, at?: Record<string, [number, number]>) {
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
  const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, true, true);
  const pref = await p.request.post('/meurpg.campaigns.v1.CampaignService/SetMyDicePreference', {
    data: { campaignId: table.campaignId, preference: 'DICE_PREFERENCE_PHYSICAL' },
    headers: { 'Connect-Protocol-Version': '1' },
  });
  expect(pref.ok()).toBeTruthy();
  const encounter = await beginAttackCombatRPC(m, table, faces, at);
  const done = async () => {
    await master.close();
    await player.close();
  };
  return { m, p, table, campaignId: table.campaignId, encounter, done };
}
