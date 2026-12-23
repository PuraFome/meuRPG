import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect, type Locator, type Page } from '@playwright/test';

import { pickChoice } from './casting-support';
import { passTurnsTo } from './combat-support';
import { test } from './diagnostics';
import { openSessionPage } from './live-session-support';
import {
  actAsBrisa,
  aimWightAtBrisa,
  brisaTable,
  goblinAttacksFar,
  logOf,
  npcCardOf,
  npcTable,
  openBane,
  openGrapple,
  openMace,
  openNpcGrapple,
  spendWightAction,
  tapFarOnMap,
  warning,
  type WarningTable,
} from './master-warning-support';
import { viewportOf, WIDTHS } from './sunlight-support';

// The screenshots of the screens of the master's warning, at 390, 768 and 1280 px, light and dark, at 2x:
// `<issue>-<state>-<antes|depois>-<width>-<claro|escuro>.png` in the folder `E2E_SHOTS_DIR` names; without it nothing runs.
// With `E2E_BEFORE=1` the spec runs on the app from before the change, where no warning opens: it shoots the same moment
// (the same list, the card just before the roll) and waits for no dialog.
//
//   E2E_SHOTS_DIR=/path/shots [E2E_BEFORE=1] npx playwright test master-warning-shots --project=chrome

const shotsDir = process.env.E2E_SHOTS_DIR;
const BEFORE = process.env.E2E_BEFORE === '1';

/** The themes to shoot: none without a folder, so the file holds no test then. */
const themes: readonly ('light' | 'dark')[] = shotsDir ? ['light', 'dark'] : [];

/** Before the change a creature past the range cannot be picked: the near Goblin is picked instead. */
const pickedTarget = BEFORE ? 'Goblin 1' : 'Capitão Goblin';

/** The far target of the stat block action is ticked: its own rows are part of the change. */
async function tickFarTarget(card: Locator): Promise<void> {
  if (!BEFORE) {
    await card.getByRole('checkbox', { name: /^Alvo: Brisa,.*fora do alcance/ }).check();
  }
}

/** The log's line of the Goblin's attack: the rules it went past, which the app from before the change does not say. */
const logLine = (log: Locator): Locator => log.getByText(BEFORE ? /Goblin 1/ : /O mestre seguiu mesmo assim/).first();

/** Saves the viewport, scrolled to `at` first. */
async function shoot(page: Page, issue: number, state: string, scheme: 'light' | 'dark', at?: Locator): Promise<void> {
  mkdirSync(shotsDir!, { recursive: true });
  if (at) {
    await at.evaluate((el) => el.scrollIntoView({ block: el.getBoundingClientRect().height < innerHeight * 0.8 ? 'center' : 'start' }));
  }
  const side = BEFORE ? 'antes' : 'depois';
  const theme = scheme === 'light' ? 'claro' : 'escuro';
  await page.screenshot({ path: join(shotsDir!, `${issue}-${state}-${side}-${page.viewportSize()!.width}-${theme}.png`), animations: 'disabled' });
}

/** Sends the call the sheet or the card makes and shoots the warning; before the change there is none to wait for. */
async function shootWarning(t: WarningTable, button: Locator, state: string, scheme: 'light' | 'dark'): Promise<void> {
  if (BEFORE) {
    await shoot(t.m, 1257, state, scheme, button);
    return;
  }
  await button.click();
  await expect(warning(t.m)).toBeVisible();
  await shoot(t.m, 1257, state, scheme);
  await t.m.keyboard.press('Escape');
  await expect(warning(t.m)).toHaveCount(0);
}

async function closeSheets(t: WarningTable): Promise<void> {
  await t.m.keyboard.press('Escape');
  await expect(t.m.getByRole('dialog')).toHaveCount(0);
}

for (const colorScheme of themes) {
  const look = { ...viewportOf(WIDTHS[0]), colorScheme, deviceScaleFactor: 2 };

  test(`fotografa o aviso, as listas de quem o mestre age e o alvo no mapa (${colorScheme})`, async ({ browser }) => {
    test.setTimeout(600_000);
    const t = await brisaTable(browser, 'Fotos do aviso', look);
    try {
      for (const width of WIDTHS) {
        await t.m.setViewportSize(viewportOf(width));
        await actAsBrisa(t);

        const cast = await openBane(t.m);
        await pickChoice(cast, pickedTarget);
        await shoot(t.m, 1258, 'alvos-da-magia', colorScheme, cast.getByText('Capitão Goblin').first());
        await shootWarning(t, cast.getByRole('button', { name: 'Conjurar Perdição' }), 'aviso-conjurar', colorScheme);
        await closeSheets(t);

        const attack = await openMace(t.m);
        await shoot(t.m, 1257, 'alvos-do-ataque', colorScheme, attack.getByText('Capitão Goblin').first());
        await closeSheets(t);

        const grapple = await openGrapple(t.m);
        await shoot(t.m, 1209, 'alvos-do-agarrao', colorScheme, grapple.getByText('Gigante do gelo').first());
        await closeSheets(t);

        const asking = await tapFarOnMap(t.m);
        await shoot(t.m, 1257, 'alvo-no-mapa', colorScheme, asking);
      }
    } finally {
      await t.done();
    }
  });

  test(`fotografa o cartão do NPC, o agarrão, a ação do bloco e o registro (${colorScheme})`, async ({ browser }) => {
    test.setTimeout(600_000);
    const t = await npcTable(browser, 'Fotos do NPC', look);
    try {
      await spendWightAction(t);
      for (const width of WIDTHS) {
        await t.m.setViewportSize(viewportOf(width));
        await openSessionPage(t.m, t.campaignId);
        const card = await aimWightAtBrisa(t.m);
        const aim = card.getByRole('combobox', { name: 'Alvo' });
        await shoot(t.m, 1252, 'alvo-do-npc-fechado', colorScheme, aim);
        await aim.click();
        await expect(t.m.getByRole('listbox')).toBeVisible();
        await shoot(t.m, 1252, 'alvo-do-npc-aberto', colorScheme);
        await t.m.keyboard.press('Escape');
        await expect(t.m.getByRole('listbox')).toHaveCount(0);
        await shootWarning(t, card.getByRole('button', { name: 'Rolar ataque' }), 'aviso-cartao-do-npc', colorScheme);

        const grapple = await openNpcGrapple(t.m);
        await shoot(t.m, 1209, 'agarrao-do-npc', colorScheme, grapple.getByLabel('Alvo', { exact: true }));
        await closeSheets(t);
      }

      await passTurnsTo(t.m, t.campaignId, 'Múmia');
      for (const width of WIDTHS) {
        await t.m.setViewportSize(viewportOf(width));
        await openSessionPage(t.m, t.campaignId);
        const use = npcCardOf(t.m, 'Múmia').getByRole('button', { name: 'Usar Olhar pavoroso' });
        await expect(use).toBeVisible();
        await tickFarTarget(npcCardOf(t.m, 'Múmia'));
        await shoot(t.m, 1261, 'acao-do-bloco', colorScheme, use);
      }

      await goblinAttacksFar(t, BEFORE ? undefined : ['MASTER_RULE_REACH']);
      for (const width of WIDTHS) {
        await t.m.setViewportSize(viewportOf(width));
        await openSessionPage(t.m, t.campaignId);
        const log = await logOf(t.m);
        const line = logLine(log);
        await expect(line).toBeVisible();
        await shoot(t.m, 1257, 'linha-no-registro', colorScheme, line);
      }
    } finally {
      await t.done();
    }
  });
}
