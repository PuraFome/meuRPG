import { expect, type Browser, type Page } from '@playwright/test';

import { combatRPC, getEncounterRPC } from './combat-support';
import { beginCreatureCombat, tableForCreatureCombat, tapCaveSquare } from './creatures-combat-support';
import { contestRPC, idOf } from './contests-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { movingTable, paintRPC, tapSquare } from './move-support';
import { pipo } from './combat-rolls-support';
import { newSignedInContext } from './support';

// Setup shared by the specs of walking, flying and dragging on a map. The creature with both speeds is Pensantus's familiar, the
// raven Nanquim (3,0 m on foot, 15,0 m flying): no SRD race flies, and an NPC of the bestiary that does is the
// master's to move.

/** Three players' screens around a combat in the cave with the raven on turn first. `look` sets every screen's width and theme. */
export async function flyingTable(browser: Browser, name: string, look: { width?: number; colorScheme?: 'light' | 'dark' } = {}) {
  const sizes = [look.width ?? 1280, look.width ?? 390, look.width ?? 390];
  const names = ['Mestre Teste', 'Jogador Teste', 'E-mail Não Verificado'] as const;
  const contexts = await Promise.all(
    names.map((who, i) => newSignedInContext(browser, who, { viewport: { width: sizes[i], height: i === 0 ? 1000 : 844 }, colorScheme: look.colorScheme })),
  );
  const [m, p, t] = [await contexts[0].newPage(), await contexts[1].newPage(), await contexts[2].newPage()];
  for (const page of [m, p, t]) {
    await page.goto('/');
  }
  const table = await tableForCreatureCombat(m, p, t, `${name} ${Date.now()}`, { hero: 'pensantus', nanquim: true });
  await beginCreatureCombat(m, table, { Pensantus: p, Toren: t, Nanquim: p }, { Nanquim: 20, Toren: 15, Pensantus: 9, 'Capitão Goblin': 2, 'Goblin 1': 2, 'Goblin 2': 2 });
  return {
    m,
    p,
    t,
    campaignId: table.campaignId,
    done: async () => {
      await endOpenSessionRPC(m, table.campaignId);
      await Promise.all(contexts.map((c) => c.close()));
    },
  };
}

export const nanquim = async (page: Page, campaignId: string) =>
  (await getEncounterRPC(page, campaignId)).combatants.find((c) => c.label === 'Nanquim') as unknown as { col?: number; row?: number; airborne?: boolean; movementUsedDft?: number };

/** Taps the raven's own square, read from the encounter (col and row are zero-based, and a zero is left out of the JSON). */
export async function tapNanquim(p: Page, campaignId: string): Promise<void> {
  const at = await nanquim(p, campaignId);
  await tapCaveSquare(p, at.col ?? 0, at.row ?? 0);
}

/** The master makes a combatant fall prone, as the "Condições" dialog does. */
export async function proneRPC(m: Page, campaignId: string, label: string): Promise<void> {
  const now = await getEncounterRPC(m, campaignId);
  await combatRPC(m, 'SetCombatantConditions', { campaignId, encounterId: now.id, combatantId: idOf(now, label), conditions: { keys: ['condition:prone'] } });
}

/** `grappler` (the player on turn) grapples `target`, who loses the contest. */
export async function grappleRPC(player: Page, master: Page, campaignId: string, grappler: string, target: string): Promise<void> {
  const enc = await getEncounterRPC(master, campaignId);
  const started = (await contestRPC(player, 'StartContest', {
    campaignId,
    encounterId: enc.id,
    initiatorId: idOf(enc, grappler),
    targetId: idOf(enc, target),
    purpose: 'CONTEST_PURPOSE_GRAPPLE',
    roll: { d20Faces: { faces: [20] } },
  })) as { contest: { id: string } };
  await contestRPC(master, 'RespondContest', {
    campaignId,
    encounterId: enc.id,
    contestId: started.contest.id,
    skill: 'CONTEST_SKILL_ATHLETICS',
    roll: { d20Faces: { faces: [1] } },
  });
}

/**
 * #964 on the "Mover" page: a halfling (Pipo, Pequeno) previews a path through an orc (Médio), a larger hostile creature,
 * and is refused through a Goblin of the bestiary (Pequeno). A wall along column 6 leaves only that creature's square to pass.
 * `onScreen` is called with each of the two screens up.
 */
export async function halflingPath(browser: Browser, name: string, look: { width?: number; colorScheme?: 'light' | 'dark' }, onScreen: (p: Page, screen: string) => Promise<void> = async () => undefined): Promise<void> {
  const wall = Array.from({ length: 14 }, (_, row): [number, number] => [6, row]).filter(([, row]) => row !== 7);
  const t = await movingTable(browser, name, { Pipo: 20, 'Goblin 1': 15, 'Capitão Goblin': 10, 'Goblin 2': 4 }, {
    character: { build: pipo },
    paint: (master, table) => paintRPC(master, table, 'MAP_LAYER_WALL', 1, wall),
    viewport: { width: look.width ?? 1280, height: 900 },
    colorScheme: look.colorScheme,
  });
  const { m, p, campaignId } = t;
  const open = async () => {
    await openSessionPage(p, campaignId);
    await p.getByRole('button', { name: 'Mover', exact: true }).click();
    await tapSquare(p, 7, 7);
  };
  const place = async (creatureKey: string, label: string) => {
    const now = await getEncounterRPC(m, campaignId);
    const added = await combatRPC(m, 'AddMonsters', { campaignId, encounterId: now.id, creatureKey, count: 1, name: label, hidden: false });
    await combatRPC(m, 'MoveCombatant', { campaignId, encounterId: now.id, combatantId: idOf(added, label), place: true });
    // The server picks the square of a placement: a move of the master's puts it in the gap.
    await combatRPC(m, 'MoveCombatant', { campaignId, encounterId: now.id, combatantId: idOf(added, label), col: 6, row: 7 });
  };
  try {
    await place('monster:orc', 'Bruto');
    await open();
    // Two squares, and the orc's counts double: 4,5 m.
    await expect(p.getByRole('status').filter({ hasText: 'Mover 4,5 m' })).toBeVisible();
    await expect(p.getByRole('button', { name: 'Mover para cá' })).toBeEnabled();
    await onScreen(p, 'Mover, halfling passa por uma criatura maior');
    const enc = await getEncounterRPC(m, campaignId);
    await combatRPC(m, 'MoveCombatant', { campaignId, encounterId: enc.id, combatantId: idOf(enc, 'Bruto'), col: 9, row: 8 });
    await place('monster:goblin', 'Batedor');
    await open();
    await expect(p.getByRole('alert').filter({ hasText: 'Inimigo no caminho' })).toBeVisible();
    await expect(p.getByRole('button', { name: 'Mover para cá' })).toBeDisabled();
    await onScreen(p, 'Mover, halfling não passa por uma criatura do seu tamanho');
  } finally {
    await t.done();
  }
}
