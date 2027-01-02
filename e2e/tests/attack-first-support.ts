import { expect, type Browser, type Locator, type Page } from '@playwright/test';

import { beginAttackCombatRPC, combatRPC, tableForCombat, toren, torenSheet } from './combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { callRPC, newSignedInContext } from './support';

// A fight on the Capitão Goblin's turn, beside Toren (a fighter, who has no reaction spell), for the master who attacks
// without scrolling (#1906).

const faces = { 'Capitão Goblin': 20, Toren: 15, 'Goblin 1': 5, 'Goblin 2': 4 };
const squares: Record<string, [number, number]> = { 'Capitão Goblin': [6, 7], 'Goblin 1': [9, 9], 'Goblin 2': [14, 10] };

export interface AttackFirst {
  m: Page;
  card: Locator;
  campaignId: string;
  encounterId: string;
  done: () => Promise<void>;
}

export async function attackFirstTable(
  browser: Browser,
  name: string,
  viewport: { width: number; height: number },
  colorScheme: 'light' | 'dark' = 'light',
): Promise<AttackFirst> {
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport, colorScheme });
  const player = await newSignedInContext(browser, 'Jogador Teste');
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, true, true, { build: toren, sheet: torenSheet });
  const { campaignId } = table;
  const encounter = await beginAttackCombatRPC(m, table, faces, squares);
  await openSessionPage(m, campaignId);
  const card = m.getByRole('region', { name: /^(Ações do|Vez do) Capitão Goblin$/ });
  await expect(card.getByRole('button', { name: 'Rolar ataque' })).toBeEnabled();
  return {
    m,
    card,
    campaignId,
    encounterId: encounter.id,
    done: async () => {
      await endOpenSessionRPC(m, campaignId);
      await master.close();
      await player.close();
    },
  };
}

/** Presses "Rolar ataque" until the app's d20 hits: a miss is taken back and rolled again. */
export async function rollUntilHit({ m, card, campaignId, encounterId }: AttackFirst): Promise<void> {
  const damage = card.getByRole('button', { name: 'Rolar dano' });
  for (let tries = 0; tries < 15; tries++) {
    await card.getByRole('button', { name: 'Rolar ataque' }).click();
    await expect(damage.or(card.locator('app-npc-result .last'))).toBeVisible();
    if (await damage.isVisible()) return;
    const log = await callRPC(m, 'meurpg.play.v1.CombatService/ListCombatLog', { campaignId, encounterId });
    await combatRPC(m, 'UndoLastAction', { campaignId, encounterId, expectedEventId: (await log.json()).undoableEventId });
    await m.reload();
  }
  throw new Error('fifteen misses in a row');
}
