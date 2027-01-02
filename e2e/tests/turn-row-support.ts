import { expect, type Browser, type Locator, type Page } from '@playwright/test';

import { combatRPC, passTurnsTo, startEncounterRPC, tableForCombat, type Encounter } from './combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { newSignedInContext } from './support';

// A long fight (#1906): the Capitão Goblin, Pensantus and eighteen goblins, of whom the seventh and the eighth share a
// total and so act in one shared turn.

const GOBLINS = 18;
const twins: Record<string, number> = { 'Goblin 7': 11, 'Goblin 8': 11 };

/** The goblins go in the order of their numbers, with faces that tie no two of them but the twins. */
function face(label: string): number {
  const number = Number(/^Goblin (\d+)$/.exec(label)?.[1] ?? 0);
  if (!number) {
    return label === 'Capitão Goblin' ? 19 : 20;
  }
  return twins[label] ?? (number < 8 ? 18 - number : 19 - number);
}

export interface LongFight {
  m: Page;
  campaignId: string;
  /** Passes the turns by the API until `label` has it, and waits for the master's page. */
  passTo: (label: string) => Promise<Encounter>;
  done: () => Promise<void>;
}

export async function longFight(
  browser: Browser,
  name: string,
  viewport: { width: number; height: number },
  colorScheme: 'light' | 'dark' = 'light',
  /** Fewer goblins make a short fight: the Capitão, Pensantus and them. */
  count = GOBLINS,
): Promise<LongFight> {
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport, colorScheme });
  const player = await newSignedInContext(browser, 'Jogador Teste');
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `${name} ${Date.now()}`, true, true);
  const { campaignId } = table;
  let enc = await startEncounterRPC(m, table, [
    { characterId: table.captainId, count: 1, hidden: false },
    // One participant is at most 10: the rest join before the initiative.
    { characterId: table.goblinId, count: Math.min(count, 10), hidden: false },
  ]);
  if (count > 10) {
    enc = await combatRPC(m, 'AddCombatants', {
      campaignId,
      encounterId: enc.id,
      participants: [{ characterId: table.goblinId, count: count - 10, hidden: false }],
    });
  }
  const goblins = enc.combatants.map((c) => c.label).filter((label) => label.startsWith('Goblin '));
  expect(goblins).toEqual(expect.arrayContaining(Array.from({ length: count }, (_, i) => `Goblin ${i + 1}`)));
  for (const c of enc.combatants) {
    enc = await combatRPC(m, 'SubmitInitiative', { campaignId, encounterId: enc.id, combatantId: c.id, d20Face: face(c.label) });
  }
  await combatRPC(m, 'BeginCombat', { campaignId, encounterId: enc.id });
  await openSessionPage(m, campaignId);
  return {
    m,
    campaignId,
    passTo: async (label) => {
      const passed = await passTurnsTo(m, campaignId, label);
      await waitForEncounterRevision([m], passed);
      return passed;
    },
    done: async () => {
      await endOpenSessionRPC(m, campaignId);
      await master.close();
      await player.close();
    },
  };
}

/** The master presses "Próximo turno" (an NPC on turn: nothing is asked). */
export async function nextTurn(m: Page): Promise<void> {
  await m.getByRole('button', { name: 'Próximo turno', exact: true }).click();
}

export const list = (m: Page): Locator => m.locator('app-order-list .order__scroll');
/** The item of the list that holds the turn: a row, or a shared turn's box. */
export const turnItem = (m: Page): Locator => m.locator('app-order-list .mo-turn');
export const rowOf = (m: Page, label: string): Locator =>
  m.locator('app-order-list li.row').filter({ has: m.getByText(label, { exact: true }) });

const edges = (target: Locator) =>
  target.evaluate((element) => {
    const box = element.getBoundingClientRect();
    return { top: box.top, bottom: box.bottom };
  });

/** The room the list has: its own box down to the window's edge, or the page between the app's bar and the turn's bar (a phone). */
export async function room(m: Page): Promise<{ top: number; bottom: number }> {
  if ((await list(m).evaluate((element) => getComputedStyle(element).overflowY)) !== 'visible') {
    const box = await edges(list(m));
    return { top: box.top, bottom: Math.min(box.bottom, await m.evaluate(() => window.innerHeight)) };
  }
  return { top: (await edges(m.locator('.app-bar'))).bottom, bottom: (await edges(m.locator('.phone__bar'))).top };
}

/** Waits until the turn's item is wholly in the list's room. */
export async function expectTurnInRoom(m: Page): Promise<void> {
  await expect
    .poll(async () => {
      const view = await room(m);
      const item = await edges(turnItem(m));
      return item.top >= view.top - 1 && item.bottom <= view.bottom + 1;
    })
    .toBe(true);
}

/** Waits until the turn's item stands at `edge` of the room, held there. */
export async function expectHeld(m: Page, edge: 'top' | 'bottom'): Promise<void> {
  await expect(turnItem(m)).toHaveClass(new RegExp(`mo-held--${edge}`));
  await expect
    .poll(async () => Math.abs((await edges(turnItem(m)))[edge] - (await room(m))[edge]))
    .toBeLessThanOrEqual(1);
}

/** Waits until the row over the turn's, `label`'s, is the first in the list's room. */
export async function expectFirst(m: Page, label: string): Promise<void> {
  await expect
    .poll(async () => {
      const off = (await edges(rowOf(m, label))).top - (await room(m)).top;
      return off >= -1 && off <= 8;
    })
    .toBe(true);
}
