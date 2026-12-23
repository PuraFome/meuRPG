import { expect, type Locator } from '@playwright/test';

import { expectScreenPasses } from './a11y-support';
import { choiceCard, pickChoice } from './casting-support';
import { passTurnsToAndWait } from './combat-support';
import { test } from './diagnostics';
import {
  actAsBrisa,
  aimWightAtBrisa,
  brisaTable,
  logOf,
  npcCardOf,
  npcTable,
  openBane,
  openGrapple,
  openMace,
  openNpcGrapple,
  revisionOf,
  spendWightAction,
  tapFarOnMap,
  warning,
  type WarningTable,
} from './master-warning-support';
import { openSessionPage } from './live-session-support';

// The master's warning (MR-014): the dialog "Isso quebra uma regra", the master's lists that show a gavel on what is out of
// the rules, and the log line, in the light and the dark theme. The rows share one fight per test.

/**
 * The open warning: "Cancelar" has the focus, the screen passes, Escape closes it and the combat was not written since
 * `before` (the revision read before the call that raised it).
 */
async function refused(t: WarningTable, ask: Locator, before: number, screen: string): Promise<void> {
  await expect(ask.getByRole('button', { name: 'Cancelar' })).toBeFocused();
  await expectScreenPasses(t.m, screen);
  await t.m.keyboard.press('Escape');
  await expect(ask).toHaveCount(0);
  expect(await revisionOf(t)).toBe(before);
}

/** Closes the sheet or dialog on top with Escape. */
async function closeSheets(t: WarningTable): Promise<void> {
  await t.m.keyboard.press('Escape');
  await expect(t.m.getByRole('dialog')).toHaveCount(0);
}

const themes = [
  ['light', 'claro'],
  ['dark', 'escuro'],
] as const;

for (const [colorScheme, theme] of themes) {
  const where = `(${colorScheme})`;
  const phone = { width: 390, height: 844, colorScheme };
  const laptop = { width: 1280, height: 900, colorScheme };

  test(`o aviso sobre a folha de conjurar, uma regra, no celular, tema ${theme}`, { tag: ['@a11y', '@MR-014', '@MR-053'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const t = await brisaTable(browser, 'Aviso na folha de conjurar', phone);
    try {
      await actAsBrisa(t);
      const sheet = await openBane(t.m);
      await pickChoice(sheet, 'Capitão Goblin');
      const before = await revisionOf(t);
      await sheet.getByRole('button', { name: 'Conjurar Perdição' }).click();
      const ask = warning(t.m);
      await expect(ask).toContainText('Fora do alcance da magia');
      await expect(ask).toContainText('Só você e o dono de Brisa veem.');
      await refused(t, ask, before, `O aviso sobre a folha de conjurar ${where}`);
      await expect(sheet).toBeVisible();
    } finally {
      await t.done();
    }
  });

  test(`o aviso sobre o cartão do NPC, alcance e ação já usada, no computador, tema ${theme}`, { tag: ['@a11y', '@MR-014'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const t = await npcTable(browser, 'Aviso no cartão do NPC', laptop);
    try {
      await spendWightAction(t);
      await openSessionPage(t.m, t.campaignId);
      const card = await aimWightAtBrisa(t.m);
      const before = await revisionOf(t);
      await card.getByRole('button', { name: 'Rolar ataque' }).click();
      const ask = warning(t.m);
      await expect(ask).toHaveAccessibleName('Isso quebra 2 regras');
      await expect(ask).toContainText('Fora do alcance');
      await expect(ask).toContainText('A ação deste turno já foi usada');
      await refused(t, ask, before, `O aviso sobre o cartão do NPC ${where}`);
    } finally {
      await t.done();
    }
  });

  test(`passar da conta de alvos de Perdição: a frase na folha e o aviso, tema ${theme}`, { tag: ['@a11y', '@MR-014', '@MR-053'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const t = await brisaTable(browser, 'Alvos demais', laptop);
    try {
      await actAsBrisa(t);
      const sheet = await openBane(t.m);
      for (const name of ['Goblin 1', 'Goblin 2', 'Wight', 'Gigante do gelo']) {
        await pickChoice(sheet, name);
      }
      await expect(sheet.getByRole('status').filter({ hasText: 'Alvos demais para este espaço: no máximo 3' })).toBeVisible();
      await expectScreenPasses(t.m, `A folha de conjurar com alvos demais ${where}`);
      const before = await revisionOf(t);
      await sheet.getByRole('button', { name: 'Conjurar Perdição' }).click();
      const ask = warning(t.m);
      await expect(ask).toContainText('no máximo 3');
      await refused(t, ask, before, `O aviso de alvos demais ${where}`);
    } finally {
      await t.done();
    }
  });

  test(`as listas de quem o mestre age e o alvo no mapa marcam o que está fora da regra, no celular, tema ${theme}`, { tag: ['@a11y', '@MR-012', '@MR-014'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const t = await brisaTable(browser, 'Listas do mestre', phone);
    try {
      await actAsBrisa(t);
      const cast = await openBane(t.m);
      const far = cast.getByRole('checkbox', { name: /^Capitão Goblin/ });
      await expect(far).toBeEnabled();
      await expect(far).toHaveAccessibleDescription(/Longe demais: alcance de/);
      await expect(cast.getByText('Fora da regra:')).toBeVisible();
      await choiceCard(cast, 'Capitão Goblin').scrollIntoViewIfNeeded();
      await expectScreenPasses(t.m, `Os alvos da magia com o martelo ${where}`);
      await closeSheets(t);

      const attack = await openMace(t.m);
      await expect(attack.getByRole('radio', { name: /^Capitão Goblin/ })).toHaveAccessibleDescription(/Longe demais/);
      await expectScreenPasses(t.m, `Os alvos do ataque com o martelo ${where}`);
      await closeSheets(t);

      const grapple = await openGrapple(t.m);
      await expect(grapple.getByRole('radio', { name: /^Gigante do gelo/ })).toHaveAccessibleDescription(/Grande demais/);
      await expectScreenPasses(t.m, `Os alvos do agarrão com o martelo ${where}`);
      await closeSheets(t);

      const asking = await tapFarOnMap(t.m);
      await expect(asking).toContainText(/Capitão Goblin: fora de alcance/);
      await expectScreenPasses(t.m, `O alvo fora da regra tocado no mapa ${where}`);
    } finally {
      await t.done();
    }
  });

  test(`o "Alvo" do NPC, o agarrão e a ação do bloco de estatísticas marcam o que está fora da regra, tema ${theme}`, { tag: ['@a11y', '@MR-014'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const t = await npcTable(browser, 'Alvos do NPC', laptop);
    try {
      await openSessionPage(t.m, t.campaignId);
      const card = await aimWightAtBrisa(t.m);
      await expect(card.getByText(/O app avisa antes de rolar\./)).toBeVisible();
      await expectScreenPasses(t.m, `O Alvo do NPC fechado, com a frase ${where}`);
      await card.getByRole('combobox', { name: 'Alvo' }).click();
      await expect(t.m.getByRole('option', { name: /^Brisa .*fora do alcance/ })).toBeVisible();
      await expectScreenPasses(t.m, `O Alvo do NPC aberto ${where}`);
      await t.m.keyboard.press('Escape');
      await expect(t.m.getByRole('listbox')).toHaveCount(0);

      const grapple = await openNpcGrapple(t.m);
      await expect(grapple.getByText(/Grande demais: no máximo um tamanho acima do Wight\./)).toBeVisible();
      await expectScreenPasses(t.m, `O agarrão do NPC contra uma criatura grande demais ${where}`);
      await closeSheets(t);

      await passTurnsToAndWait(t.m, t.campaignId, 'Múmia', t.m);
      const mummy = npcCardOf(t.m, 'Múmia');
      const brisa = mummy.getByRole('checkbox', { name: /^Alvo: Brisa,.*fora do alcance/ });
      await brisa.check();
      await expectScreenPasses(t.m, `Os alvos da ação do bloco, um fora da distância ${where}`);
      const before = await revisionOf(t);
      await mummy.getByRole('button', { name: 'Usar Olhar pavoroso' }).click();
      const ask = warning(t.m);
      await expect(ask).toContainText('Fora do alcance da ação');
      await refused(t, ask, before, `O aviso sobre a ação do bloco ${where}`);
    } finally {
      await t.done();
    }
  });
}

test('"Fazer mesmo assim" manda o ataque do NPC e o registro guarda as regras', { tag: ['@a11y', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await npcTable(browser, 'Seguir mesmo assim', { width: 1280, height: 900, colorScheme: 'light' });
  try {
    await spendWightAction(t);
    await openSessionPage(t.m, t.campaignId);
    const card = await aimWightAtBrisa(t.m);
    await card.getByRole('button', { name: 'Rolar ataque' }).click();
    const ask = warning(t.m);
    await ask.getByRole('button', { name: 'Fazer mesmo assim' }).click();
    await expect(ask).toHaveCount(0);
    const log = await logOf(t.m);
    await expect(log).toContainText(/O mestre seguiu mesmo assim: .*fora do alcance/);
    await expect(log).toContainText(/O mestre seguiu mesmo assim: .*a ação deste turno já foi usada/);
    await expect(log.getByText('Só você vê').first()).toBeVisible();
    await expectScreenPasses(t.m, 'O registro depois de seguir mesmo assim (light)');
  } finally {
    await t.done();
  }
});
