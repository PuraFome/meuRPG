import { expect, type Locator, type Page } from '@playwright/test';
import { expectScreenPasses } from './a11y-support';
import { clickStartCombat, showMapTool } from './live-session-support';
import { callRPC } from './support';

// The rows of the monsters' kinds in "Iniciar combate" (MR-043): each kind has its number and its own "Escondido no início".

/** The row of one kind, found by its name. */
export function kindRow(dialog: Locator, namePt: string): Locator {
  return dialog.getByTestId('monster-kind').filter({ has: dialog.page().getByRole('group', { name: `Quantos ${namePt}`, exact: true }) });
}

/** The switch of one kind. An NPC of the campaign may have the kind's name, so a kind's controls are always read inside its row. */
export function kindSwitch(dialog: Locator, namePt: string): Locator {
  return kindRow(dialog, namePt).getByRole('switch', { name: `Escondido no início: ${namePt}`, exact: true });
}

/** The dialog has read who can fight and no control of it waits: its main button can go. */
async function expectDialogReady(dialog: Locator): Promise<void> {
  await expect(dialog.getByRole('button', { name: 'Iniciar combate' })).toBeEnabled();
}

/** The number's two buttons are 40 px or more, and the switch answers a press 19 px above and below its middle (a 40 px target around a smaller track). */
async function expectKindTargets(dialog: Locator, namePt: string, where: string): Promise<void> {
  for (const action of ['Menos um', 'Mais um']) {
    const box = (await kindRow(dialog, namePt).getByRole('button', { name: `${action} ${namePt}`, exact: true }).boundingBox())!;
    expect(Math.min(box.width, box.height), `"${action} ${namePt}" ${where}`).toBeGreaterThanOrEqual(40);
  }
  const hits = await kindSwitch(dialog, namePt).evaluate((el) => {
    el.scrollIntoView({ block: 'center' });
    const box = el.getBoundingClientRect();
    const x = box.left + box.width / 2;
    const y = box.top + box.height / 2;
    return [y - 19, y + 19].map((at) => document.elementFromPoint(x, at)?.closest('[role="switch"]') === el);
  });
  expect(hits, `o alvo do interruptor de ${namePt} ${where}`).toEqual([true, true]);
}

/** Keeps two kinds (two Goblins and a Bandido) on a battle point, for scanStartKindStates. */
export async function keepTwoKinds(master: Page, campaignId: string, mapPointId: string): Promise<void> {
  const saved = await callRPC(master, 'meurpg.play.v1.EncounterService/SaveBattleEncounter', {
    campaignId,
    mapPointId,
    encounter: { monsters: [{ creatureKey: 'monster:goblin', count: 2 }, { creatureKey: 'monster:bandit', count: 1 }] },
  });
  expect(saved.ok(), await saved.text()).toBeTruthy();
}

/** From the master's "Encontros" tool: the states of the kinds' rows of a kept encounter (a changed number, "Fora do combate", a kind
 * shown) and the rows of monsters picked from the bestiary in the same dialog, each through axe and the 40 px targets. */
export async function scanStartKindStates(master: Page, pointName: string, where: string): Promise<void> {
  await showMapTool(master, 'Encontros');
  await master.locator('.enc', { hasText: pointName }).getByRole('button', { name: 'Começar este combate' }).click();
  const dialog = master.getByRole('dialog', { name: 'Iniciar combate' });
  await expect(dialog.getByTestId('monster-kind')).toHaveCount(2);
  await expectDialogReady(dialog);

  await kindRow(dialog, 'Goblin').getByRole('button', { name: 'Mais um Goblin', exact: true }).click();
  await expect(kindRow(dialog, 'Goblin')).toContainText('No encontro: 2');
  await dialog.getByRole('button', { name: 'Menos um Bandido', exact: true }).click();
  await expect(kindRow(dialog, 'Bandido')).toContainText('Fora do combate');
  await expect(kindSwitch(dialog, 'Bandido')).toBeDisabled();
  await expectDialogReady(dialog);
  await expectScreenPasses(master, `Iniciar combate, um número mudado e um tipo fora do combate ${where}`);

  await kindSwitch(dialog, 'Goblin').click();
  await expect(kindSwitch(dialog, 'Goblin')).toHaveAttribute('aria-checked', 'false');
  await expect(kindRow(dialog, 'Goblin')).toContainText('À vista no início');
  await expectDialogReady(dialog);
  await expectScreenPasses(master, `Iniciar combate, um tipo à vista ${where}`);
  await expectKindTargets(dialog, 'Goblin', where);
  await dialog.getByRole('button', { name: 'Cancelar' }).click();
  await expect(dialog).toBeHidden();

  await clickStartCombat(master);
  await expectDialogReady(dialog);
  const search = dialog.getByRole('combobox', { name: 'Adicionar criatura' });
  await search.fill('bandit');
  await dialog.getByRole('option').filter({ has: master.locator('.pick__pt', { hasText: /^Bandido$/ }) }).click();
  await expect(kindRow(dialog, 'Bandido')).toBeVisible();
  await expect(dialog.getByRole('listbox')).toBeHidden();
  await expectDialogReady(dialog);
  await expectScreenPasses(master, `Iniciar combate, um monstro escolhido no diálogo ${where}`);
  await expectKindTargets(dialog, 'Bandido', where);
  await dialog.getByRole('button', { name: 'Cancelar' }).click();
  await expect(dialog).toBeHidden();
}
