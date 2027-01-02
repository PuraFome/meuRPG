import { expect, type Browser, type Page } from '@playwright/test';
import { expectScreenPasses } from './a11y-support';
import { combatRPC, getEncounterRPC, type Encounter } from './combat-support';
import { openRollMode } from './hidden-attack-support';
import { editorRoute } from './editor-support';
import { beginFogCombat, sessionRoute, type FogOptions } from './fog-support';
import { HEARD, SEEN, atLightTable, openListeningSceneRPC, setBaseLightRPC, type LightScene } from './light-support';
import { callRPC, openActionTab, viaTargetList } from './support';

// The screens of the light (MR-036), walked state by state: `look` checks (and a screenshot driver photographs) each one.

export type Look = (page: Page, state: string) => Promise<void>;

export interface LightWalk {
  walk: (scene: LightScene, look: Look) => Promise<void>;
  options: FogOptions;
}

/** The scene action's form with the mark ticked, and the marked action's row, in the map editor (which edits nothing on a phone). */
async function walkActionForm({ table, mp }: LightScene, look: Look): Promise<void> {
  await openListeningSceneRPC(mp, table);
  await mp.goto(editorRoute(table.campaignId, table.mapId));
  await mp.getByRole('button', { name: /^A porta da guarita/ }).first().click();
  const row = mp.getByRole('button', { name: `Editar ${HEARD}` });
  await row.scrollIntoViewIfNeeded();
  await look(mp, 'linha-marcada');
  await row.click();
  const tick = mp.getByRole('checkbox', { name: /Pela audição ou pelo olfato/ });
  await expect(tick).toBeChecked();
  await tick.focus();
  await look(mp, 'formulario-acao');
}

/** "Pedir um teste" with the mark, the master's roll for Toren (dim light: two d20), then Toren's own sheet and its reason. */
async function walkAskAndRoll({ table, mp, bp }: LightScene, look: Look): Promise<void> {
  await setBaseLightRPC(mp, table, 'LIGHT_LEVEL_DIM');
  // The light is read on the map of the open scene (or of a combat): without one a check knows none.
  await openListeningSceneRPC(mp, table);
  await mp.goto(sessionRoute(table.campaignId));
  // On a wide screen the master's session opens on the map; the scene's tab holds the button.
  if (mp.viewportSize()!.width >= 768) {
    await mp.getByRole('tab', { name: 'Cena' }).click();
  }
  await mp.getByRole('button', { name: 'Pedir teste em grupo' }).click();
  const ask = mp.getByTestId('group-ask');
  await ask.getByLabel('Teste', { exact: true }).selectOption('skill:perception');
  const mark = ask.getByRole('checkbox', { name: /Pela audição ou pelo olfato/ });
  // The box itself is visually hidden: the words are what a finger touches.
  await ask.getByText('Pela audição ou pelo olfato').click();
  await expect(mark).toBeChecked();
  await mark.focus();
  await look(mp, 'pedir-teste');
  await ask.getByText('Pela audição ou pelo olfato').click();
  await expect(mark).not.toBeChecked();
  await ask.getByRole('button', { name: 'Pedir o teste' }).click();
  const open = mp.getByTestId('group-open');
  await open.getByRole('button', { name: 'Rolar por Toren' }).click();
  await open.getByRole('button', { name: 'Digitar o resultado' }).click();
  await expect(open.getByLabel('Segundo d20')).toBeVisible();
  await look(mp, 'mestre-rola-dois-d20');

  await bp.goto(sessionRoute(table.campaignId));
  const sheet = bp.getByRole('dialog');
  // The player's own sheet knows the light before the roll: two d20 at once.
  await sheet.getByRole('button', { name: 'Digitar o resultado' }).click();
  await expect(sheet.getByLabel('Segundo d20')).toBeVisible();
  await look(bp, 'grupo-dois-d20');
  await sheet.getByLabel('Primeiro d20').fill('17');
  await sheet.getByLabel('Segundo d20').fill('4');
  await sheet.getByRole('button', { name: /^Confirmar/ }).click();
  await expect(sheet.getByText('Você está na penumbra: desvantagem na Percepção')).toBeVisible();
  await look(bp, 'grupo-razao');
}

/** A player's Perception roll in a scene, in dim light: the reason on the result. */
async function walkSceneReason({ table, mp, bp }: LightScene, look: Look): Promise<void> {
  await setBaseLightRPC(mp, table, 'LIGHT_LEVEL_DIM');
  await openListeningSceneRPC(mp, table);
  await bp.goto(sessionRoute(table.campaignId));
  await bp.getByRole('button', { name: `Rolar ${SEEN}` }).click();
  const sheet = bp.getByRole('dialog', { name: `Rolar ${SEEN}` });
  await sheet.getByRole('button', { name: 'Digitar o resultado' }).click();
  await sheet.getByLabel(/Role 1d20 para/).fill('17');
  await sheet.getByRole('button', { name: /^Confirmar/ }).click();
  await sheet.getByLabel('Primeiro d20').fill('17');
  await sheet.getByLabel('Segundo d20').fill('4');
  await sheet.getByRole('button', { name: /^Confirmar/ }).click();
  await expect(sheet.getByText('Você está na penumbra: desvantagem na Percepção')).toBeVisible();
  await look(bp, 'cena-razao');
}

/** A player's attack at a creature that does not see them, in the dark: the mode and its reason. */
async function walkUnseenAttack({ table, mp, ap }: LightScene, look: Look): Promise<void> {
  await beginFogCombat(mp, table);
  const encounter = await getEncounterRPC(mp, table.campaignId);
  const goblin = encounter.combatants.find((c) => c.label === 'Goblin 1')!;
  await combatRPC(mp, 'MoveCombatant', { campaignId: table.campaignId, encounterId: encounter.id, combatantId: goblin.id, col: 6, row: 8 });
  await ap.goto(sessionRoute(table.campaignId));
  const actions = await openActionTab(ap, 'Ataques');
  await actions.getByRole('button', { name: 'Atacar com Golpe desarmado' }).click();
  const sheet = ap.getByRole('dialog');
  await viaTargetList(ap, sheet);
  await sheet.getByRole('radiogroup').getByText('Goblin 1', { exact: true }).click();
  const mode = sheet.getByRole('radiogroup', { name: 'Como rolar o d20' });
  await expect(mode.getByRole('radio', { name: /Vantagem/ }).first()).toBeChecked();
  await mode.scrollIntoViewIfNeeded();
  await look(ap, 'ataque-nao-visto');
}

/** The master's attack with a bestiary creature on a map with no fog: the picker's sentence about the light. */
async function walkFoglessPicker({ table, mp }: LightScene, look: Look): Promise<void> {
  const started = await callRPC(mp, 'meurpg.play.v1.CombatService/StartEncounter', {
    campaignId: table.campaignId,
    idempotencyKey: crypto.randomUUID(),
    name: 'Guarita sem névoa',
    participants: [],
    monsters: [{ creatureKey: 'monster:goblin', count: 1 }],
    monstersHidden: false,
  });
  expect(started.ok(), await started.text()).toBeTruthy();
  let encounter = (await started.json()).encounter as Encounter;
  for (const c of encounter.combatants) {
    encounter = await combatRPC(mp, 'SubmitInitiative', { campaignId: table.campaignId, encounterId: encounter.id, combatantId: c.id, d20Face: c.label.startsWith('Goblin') ? 20 : 2 });
  }
  for (const [i, c] of encounter.combatants.entries()) {
    encounter = await combatRPC(mp, 'MoveCombatant', { campaignId: table.campaignId, encounterId: encounter.id, combatantId: c.id, col: 5 + i, row: 8 });
  }
  await combatRPC(mp, 'BeginCombat', { campaignId: table.campaignId, encounterId: encounter.id });
  await mp.goto(sessionRoute(table.campaignId));
  await mp.locator('label', { hasText: 'Cimitarra' }).click();
  await mp.getByRole('combobox', { name: 'Alvo' }).click();
  await mp.getByRole('option', { name: /Toren/ }).click();
  // The map's note is the d20 choice's, folded on the master's card.
  await openRollMode(mp.locator('app-npc-card'));
  const note = mp.getByTestId('no-fog-note');
  await expect(note).toBeVisible();
  await note.scrollIntoViewIfNeeded();
  await look(mp, 'npc-sem-nevoa');
}

/** The mark on the master's live list of the open scene's actions. */
async function walkLiveList({ table, mp }: LightScene, look: Look): Promise<void> {
  await openListeningSceneRPC(mp, table);
  await mp.goto(sessionRoute(table.campaignId));
  // On a wide screen the master's session opens on the map; the scene's tab holds the list.
  if (mp.viewportSize()!.width >= 768) {
    await mp.getByRole('tab', { name: 'Cena' }).click();
  }
  const row = mp.getByRole('region', { name: 'Ações e rolagens' }).locator('.sa__item').filter({ hasText: HEARD });
  await expect(row).toContainText('Pela audição ou pelo olfato');
  await row.scrollIntoViewIfNeeded();
  await look(mp, 'lista-ao-vivo');
}

export const lightWalks = {
  form: { walk: walkActionForm, options: {} },
  list: { walk: walkLiveList, options: {} },
  ask: { walk: walkAskAndRoll, options: {} },
  scene: { walk: walkSceneReason, options: {} },
  unseen: { walk: walkUnseenAttack, options: {} },
  nofog: { walk: walkFoglessPicker, options: { noFog: true } },
} satisfies Record<string, LightWalk>;

/** Runs one walk at its own table. */
export async function walkLight(browser: Browser, name: keyof typeof lightWalks, look: Look, context: Parameters<typeof atLightTable>[4] = {}): Promise<void> {
  const { walk, options }: LightWalk = lightWalks[name];
  await atLightTable(browser, options, `Luz ${name}`, (scene) => walk(scene, look), context);
}

/** The rows of the accessibility files: each walk, checked state by state, in the two themes at the widths given. */
export async function scanLight(browser: Browser, names: readonly (keyof typeof lightWalks)[], colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const viewport = { width, height: width < 768 ? 844 : 800 };
  for (const name of names) {
    await walkLight(browser, name, (page, state) => expectScreenPasses(page, `Luz, ${state} (${colorScheme}, ${width}px)`), { viewport, colorScheme });
  }
}
