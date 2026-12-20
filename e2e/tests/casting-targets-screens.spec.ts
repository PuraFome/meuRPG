import { type Browser, expect, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { expectScreenPasses } from './a11y-support';
import { moveTo, tableForFog } from './fog-support';
import { attackCombatSquares, beginAttackCombatRPC, setGridRPC, tableForCombat } from './combat-support';
import { openCastOf, pickSlotRadio, pickTargetOf, tableForCasting } from './casting-support';
import {
  BEFORE,
  distantNael,
  distantNaelSheet,
  gateNael,
  gateNaelSheet,
  shootTargets,
  sizeTo,
  targetsShotScale,
  targetsWidths,
  twinnedNael,
  twinnedNaelSheet,
  whenNew,
} from './casting-targets-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { orla, orlaSheet } from './rests-support';
import { beginTheatreRPC, secondPlayer, startTheatreRPC, theatreTable } from './theatre-support';
import { authStatePath, openActionTab, viaTargetList } from './support';

// The screens of who a spell may name and roll for, before and after (S1 of fix/casting-targets). The checks run in a normal run;
// with `E2E_SHOTS_DIR` set the same run saves each state at 390, 768 and 1280 in the scheme of the run, as
// `<issue>-<state>-<width>-<claro|escuro>.png`. With `E2E_BEFORE=1` the assertions on what the change adds are skipped, so the same
// spec shoots the stack from before it.

type Scheme = 'light' | 'dark';

/** A spell that can be cast at more than one level asks for the slot first: the first one offered is taken. */
async function pickSlotIfAsked(sheet: Locator): Promise<void> {
  const slot = sheet.getByRole('radio', { name: /nível/ }).first();
  if (await slot.isVisible()) {
    await slot.locator('xpath=ancestor::label').click();
  }
}

/** Opens the player's turn at `width` and the cast or attack sheet of `button` in the tab, on its list of targets. */
async function openCombatSheet(p: Page, campaignId: string, width: number, tab: 'Ataques' | 'Magias', button: string): Promise<Locator> {
  await sizeTo(p, width);
  await openSessionPage(p, campaignId);
  await expect(p.getByRole('heading', { name: 'Sua vez, Nael' })).toBeVisible();
  await openActionTab(p, tab);
  await p.getByRole('button', { name: button }).click();
  const sheet = p.getByRole('dialog', { name: button });
  await viaTargetList(p, sheet);
  await expect(sheet).toBeVisible();
  return sheet;
}

/** #1210: Fire Bolt at "Alvo" (the attack sheet) and Guiding Bolt at "Alvos" (the cast sheet): the caster is a row of each. */
async function casterTargets(p: Page, campaignId: string, width: number, scheme: Scheme): Promise<void> {
  const attack = await openCombatSheet(p, campaignId, width, 'Ataques', 'Atacar com Raio de Fogo');
  await whenNew(async () => {
    await expect(attack.locator('label.target', { hasText: 'Nael' })).toBeVisible();
  });
  await expectScreenPasses(p, `Raio de Fogo, os alvos (${scheme}, ${width}px)`);
  await shootTargets(p, 1210, 'raio-de-fogo-alvos', width, scheme, attack.locator('label.target', { hasText: 'Nael' }), attack.locator('label.target', { hasText: 'Capitão Goblin' }));
  const cast = await openCombatSheet(p, campaignId, width, 'Magias', 'Conjurar Raio Guiador');
  await pickSlotIfAsked(cast);
  await whenNew(async () => {
    await expect(cast.locator('label.target', { hasText: 'Nael' }).getByText('você')).toBeVisible();
  });
  await expectScreenPasses(p, `Raio Guiador, os alvos (${scheme}, ${width}px)`);
  await shootTargets(p, 1210, 'raio-guiador-alvos', width, scheme, cast.locator('label.target', { hasText: 'Nael' }), cast.locator('label.target', { hasText: 'Capitão Goblin' }));
}

/** #1103: Hold Person with "Magia Distante" ticked: the Capitão is past 120 ft, Goblin 1 is not. */
async function holdPersonDistant(p: Page, campaignId: string, width: number, scheme: Scheme): Promise<void> {
  const sheet = await openCombatSheet(p, campaignId, width, 'Magias', 'Conjurar Imobilizar Pessoa');
  await pickSlotIfAsked(sheet);
  await sheet.locator('label', { hasText: 'Goblin 2' }).click(); // 45 ft: in reach without Distant Spell
  await sheet.locator('label', { hasText: 'Magia Distante' }).click();
  await expect(sheet.getByRole('checkbox', { name: /Magia Distante/ })).toBeChecked();
  const far = sheet.locator('label.target', { hasText: 'Capitão Goblin' });
  await whenNew(async () => {
    await expect(far.getByText('Longe demais, mesmo com Magia Distante')).toBeVisible();
    await expect(sheet.locator('label.target', { hasText: 'Goblin 1' }).getByText('Longe demais')).toHaveCount(0); // 95 ft: in reach with it
  });
  await expectScreenPasses(p, `Imobilizar Pessoa com Magia Distante (${scheme}, ${width}px)`);
  await shootTargets(p, 1103, 'magia-distante', width, scheme, far);
}

/** #1103 and #1210 in a grid combat of a sorcerer with Distant Spell; the map has 40 columns so that a creature can be past 120 ft. */
async function gridCastScreens(browser: Browser, scheme: Scheme): Promise<void> {
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste'] as const).map((user) =>
      browser.newContext({ storageState: authStatePath(user), colorScheme: scheme, viewport: { width: 1280, height: 800 }, ...targetsShotScale }),
    ),
  );
  const [m, p] = await Promise.all(contexts.map((c) => c.newPage()));
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const table = await tableForCombat(m, p, `Telas dos alvos ${Date.now()}`, true, false, { build: distantNael, sheet: distantNaelSheet });
    campaignId = table.campaignId;
    await setGridRPC(m, campaignId, table.mapId, 40);
    await beginAttackCombatRPC(
      m,
      table,
      { Nael: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 },
      { ...attackCombatSquares, Nael: [1, 1], 'Capitão Goblin': [31, 20], 'Goblin 1': [20, 1], 'Goblin 2': [10, 8] },
    );
    for (const width of targetsWidths) {
      await casterTargets(p, campaignId, width, scheme);
      await holdPersonDistant(p, campaignId, width, scheme);
    }
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await Promise.all(contexts.map((c) => c.close()));
  }
}

/** The "Distância de <nome>" group of the combat sheet (#1475): "Ao alcance" is the default, "Além do alcance" the other. */
async function theatreReach(p: Page, campaignId: string, width: number, scheme: Scheme): Promise<void> {
  const sheet = await openCombatSheet(p, campaignId, width, 'Magias', 'Conjurar Imobilizar Pessoa');
  await pickSlotIfAsked(sheet);
  await sheet.locator('label', { hasText: 'Capitão Goblin' }).click();
  const group = sheet.getByRole('radiogroup', { name: 'Distância de Capitão Goblin' });
  await whenNew(async () => {
    await expect(group.getByRole('radio', { name: 'Ao alcance' })).toBeChecked();
    await expect(group.getByRole('radio', { name: 'Além do alcance' })).not.toBeChecked();
  });
  await expectScreenPasses(p, `Combate sem mapa, a distância do alvo (${scheme}, ${width}px)`);
  await shootTargets(p, 1475, 'teatro-alcance', width, scheme, group, sheet.locator('label.target', { hasText: 'Capitão Goblin' }));
  await whenNew(async () => {
    await group.getByRole('radio', { name: 'Além do alcance' }).click();
    await expect(group.getByRole('radio', { name: 'Além do alcance' })).toBeChecked();
  });
  await expectScreenPasses(p, `Combate sem mapa, o alvo além do alcance (${scheme}, ${width}px)`);
  await shootTargets(p, 1475, 'teatro-alem', width, scheme, group, sheet.locator('label.target', { hasText: 'Capitão Goblin' }));
}

/** #1475: Magic Missile in a combat with no map: each dart row that has a dart asks the same mark (a ranged spell with no attack roll). */
async function theatreDarts(p: Page, campaignId: string, width: number, scheme: Scheme): Promise<void> {
  const sheet = await openCombatSheet(p, campaignId, width, 'Magias', 'Conjurar Mísseis Mágicos');
  await pickSlotIfAsked(sheet);
  const group = sheet.getByRole('radiogroup', { name: 'Distância de Capitão Goblin' });
  // The sheet may already have dealt every dart to the only target (its plus button is then aria-disabled).
  const plus = sheet.getByRole('button', { name: 'Pôr um dardo em Capitão Goblin' });
  if ((await plus.getAttribute('aria-disabled')) !== 'true' && (await plus.isEnabled())) {
    await plus.click();
  }
  await expect(sheet.getByRole('group', { name: 'Dardos em Capitão Goblin' })).toBeVisible();
  await whenNew(async () => {
    await expect(group.getByRole('radio', { name: 'Ao alcance' })).toBeChecked();
    await expect(group.getByRole('radio', { name: 'Além do alcance' })).not.toBeChecked();
  });
  await expectScreenPasses(p, `Mísseis Mágicos sem mapa, a distância do alvo (${scheme}, ${width}px)`);
  await shootTargets(p, 1475, 'teatro-dardos', width, scheme, group, sheet.getByRole('group', { name: 'Dardos em Capitão Goblin' }));
  await whenNew(async () => {
    await group.getByRole('radio', { name: 'Além do alcance' }).click();
    await expect(group.getByRole('radio', { name: 'Além do alcance' })).toBeChecked();
  });
  await shootTargets(p, 1475, 'teatro-dardos-alem', width, scheme, group, sheet.getByRole('group', { name: 'Dardos em Capitão Goblin' }));
}

/** #1475 (a): a combat with no map, a spell with no attack roll at another creature. */
async function theatreCastScreens(browser: Browser, scheme: Scheme): Promise<void> {
  const t = await theatreTable(browser, `Telas do alcance ${Date.now()}`, { build: distantNael, sheet: distantNaelSheet }, false);
  try {
    await t.p.emulateMedia({ colorScheme: scheme });
    await t.m.emulateMedia({ colorScheme: scheme });
    const enc = await startTheatreRPC(t.m, t.table, [{ characterId: t.table.captainId, count: 1, hidden: false }]);
    await beginTheatreRPC(t.m, t.table, enc, { Nael: 20, 'Capitão Goblin': 5 });
    for (const width of targetsWidths) {
      await theatreReach(t.p, t.campaignId, width, scheme);
      await theatreDarts(t.p, t.campaignId, width, scheme);
    }
  } finally {
    await t.done();
  }
}

/** #1475 (b): outside a fight, a Touch spell at a second player whose distance is unknown. */
async function outsideReach(p: Page, campaignId: string, width: number, scheme: Scheme): Promise<void> {
  await sizeTo(p, width);
  await openSessionPage(p, campaignId);
  const sheet = await openCastOf(p, 'Armadura Arcana');
  await pickSlotRadio(sheet, '1º nível');
  await pickTargetOf(sheet, 'Orla');
  const group = sheet.getByRole('radiogroup', { name: 'Distância de Orla' });
  await whenNew(async () => {
    await expect(group.getByRole('radio', { name: 'A mais de 1,5 m' })).toBeVisible();
    await expect(group.getByRole('radio', { name: 'Ao alcance' })).toBeChecked();
  });
  await expectScreenPasses(p, `Conjurar fora do combate, a distância de Orla (${scheme}, ${width}px)`);
  await shootTargets(p, 1475, 'fora-alcance', width, scheme, group, sheet.locator('label', { hasText: 'Orla' }));
  await whenNew(async () => {
    await group.getByRole('radio', { name: 'A mais de 1,5 m' }).click();
    await expect(group.getByRole('radio', { name: 'A mais de 1,5 m' })).toBeChecked();
  });
  await shootTargets(p, 1475, 'fora-alem', width, scheme, group, sheet.locator('label', { hasText: 'Orla' }));
}

async function outsideCastScreens(browser: Browser, scheme: Scheme): Promise<void> {
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste'] as const).map((user) =>
      browser.newContext({ storageState: authStatePath(user), colorScheme: scheme, viewport: { width: 390, height: 844 }, ...targetsShotScale }),
    ),
  );
  const [m, p] = await Promise.all(contexts.map((c) => c.newPage()));
  let campaignId = '';
  let friend: Awaited<ReturnType<typeof secondPlayer>> | null = null;
  try {
    await Promise.all([m.goto('/'), p.goto('/')]);
    const table = await tableForCasting(m, p, `Telas fora do combate ${Date.now()}`);
    campaignId = table.campaignId;
    friend = await secondPlayer(browser, m, campaignId, orla, orlaSheet);
    for (const width of targetsWidths) {
      await outsideReach(p, campaignId, width, scheme);
    }
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await friend?.close();
    await Promise.all(contexts.map((c) => c.close()));
  }
}

for (const scheme of ['light', 'dark'] as const) {
  const theme = scheme === 'light' ? 'claro' : 'escuro';
  test(
    `as telas do alvo da magia em combate com mapa: o conjurador na lista e a Magia Distante, no tema ${theme}`,
    { tag: ['@a11y', '@MR-048'] },
    async ({ browser }) => {
      test.setTimeout(420_000);
      await gridCastScreens(browser, scheme);
    },
  );
  test(
    `a tela da distância do alvo em combate sem mapa, no tema ${theme}`,
    { tag: ['@a11y', '@MR-048'] },
    async ({ browser }) => {
      test.setTimeout(420_000);
      await theatreCastScreens(browser, scheme);
    },
  );
  test(
    `a tela da distância do alvo fora do combate, no tema ${theme}`,
    { tag: ['@a11y', '@MR-048'] },
    async ({ browser }) => {
      test.setTimeout(420_000);
      await outsideCastScreens(browser, scheme);
    },
  );
}

/** #1180: outside a fight, a spell at a player who stands behind a wall of the cave the caster knows: the target reads "Atrás de cobertura total.". */
async function behindWall(browser: Browser, scheme: Scheme): Promise<void> {
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste', 'E-mail Não Verificado'] as const).map(
      (user) =>
        browser.newContext({
          storageState: authStatePath(user),
          colorScheme: scheme,
          viewport: { width: 390, height: 844 },
          ...targetsShotScale,
        }),
    ),
  );
  const [m, p, t] = await Promise.all(contexts.map((c) => c.newPage()));
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/'), t.goto('/')]);
    // Pensantus at (6, 10) and Toren at (8, 10): the wall of the cave at (7, 10) stands between them, in a map with no fog.
    const table = await tableForFog(
      m,
      p,
      t,
      `Telas atrás da parede ${Date.now()}`,
      {
        noFog: true,
        pensantusAt: { col: 6, row: 10 },
        torenAt: { col: 8, row: 10 },
        spells: ['spell:magic-missile'],
      },
    );
    campaignId = table.campaignId;
    for (const width of targetsWidths) {
      await sizeTo(p, width);
      await openSessionPage(p, campaignId);
      const sheet = await openCastOf(p, 'Mísseis Mágicos');
      await pickSlotRadio(sheet, '1º nível');
      const toren = sheet.locator('label', { hasText: 'Toren' });
      await whenNew(async () => {
        await expect(
          toren.getByText('Atrás de cobertura total.'),
        ).toBeVisible();
      });
      await expectScreenPasses(
        p,
        `Conjurar fora do combate, um alvo atrás da parede (${scheme}, ${width}px)`,
      );
      await shootTargets(p, 1180, 'fora-cobertura', width, scheme, toren);
    }
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await Promise.all(contexts.map((c) => c.close()));
  }
}

/** #1360: Gate's cast sheet at each width, then its result with the master's note. */
async function gateWidths(t: Awaited<ReturnType<typeof theatreTable>>, scheme: Scheme): Promise<void> {
  const openGate = async (width: number): Promise<Locator> => {
    await sizeTo(t.p, width);
    await openSessionPage(t.p, t.campaignId);
    await expect(
      t.p.getByRole('heading', { name: 'Sua vez, Nael' }),
    ).toBeVisible();
    await openActionTab(t.p, 'Magias');
    await t.p.getByRole('button', { name: 'Conjurar Portal' }).click();
    const sheet = t.p.getByRole('dialog', { name: 'Conjurar Portal' });
    await pickSlotIfAsked(sheet);
    await expect(sheet).toBeVisible();
    return sheet;
  };
  // The sheet before the cast, at each width: the cast spends the action, so it is cast once, below.
  for (const width of targetsWidths) {
    const sheet = await openGate(width);
    await expectScreenPasses(
      t.p,
      `Portal, a tela de conjurar (${scheme}, ${width}px)`,
    );
    await shootTargets(t.p, 1360, 'portal', width, scheme, sheet);
    await sheet.getByRole('button', { name: 'Cancelar' }).click();
  }
  if (BEFORE) {
    // Before the change the Cast button of Gate stays off (it asks for a creature): the sheets above are the state.
    return;
  }
  const sheet = await openGate(targetsWidths[0]);
  await sheet.getByRole('button', { name: /^Conjurar Portal/ }).click();
  const note = sheet.getByText(
    'O portal, o plano e a criatura chamada pelo nome são do mestre.',
  );
  for (const width of targetsWidths) {
    await sizeTo(t.p, width);
    await whenNew(async () => {
      await expect(note).toBeVisible();
    });
    await expectScreenPasses(
      t.p,
      `Portal, o aviso do mestre (${scheme}, ${width}px)`,
    );
    await shootTargets(t.p, 1360, 'portal-nota', width, scheme, note);
  }
}

/** #1360: the combat cast sheet of Gate (Portal): the spell asks no creature, and the sheet says what is the master's. */
async function gateScreens(browser: Browser, scheme: Scheme): Promise<void> {
  const t = await theatreTable(
    browser,
    `Telas do Portal ${Date.now()}`,
    { build: gateNael, sheet: gateNaelSheet },
    false,
  );
  try {
    await t.p.emulateMedia({ colorScheme: scheme });
    await t.m.emulateMedia({ colorScheme: scheme });
    const enc = await startTheatreRPC(t.m, t.table, [
      { characterId: t.table.captainId, count: 1, hidden: false },
    ]);
    await beginTheatreRPC(t.m, t.table, enc, { Nael: 20, 'Capitão Goblin': 5 });
    await gateWidths(t, scheme);
  } finally {
    await t.done();
  }
}

for (const scheme of ['light', 'dark'] as const) {
  const theme = scheme === 'light' ? 'claro' : 'escuro';
  test(
    `a tela do alvo atrás da parede fora do combate, no tema ${theme}`,
    { tag: ['@a11y', '@MR-048'] },
    async ({ browser }) => {
      test.setTimeout(420_000);
      await behindWall(browser, scheme);
    },
  );
  test(
    `a tela de conjurar Portal em combate, no tema ${theme}`,
    { tag: ['@a11y', '@MR-048'] },
    async ({ browser }) => {
      test.setTimeout(420_000);
      await gateScreens(browser, scheme);
    },
  );
}

/** #1475: Hold Person with Twinned Spell in a combat with no map: the second target asks the mark of the first. */
async function twinnedReach(p: Page, campaignId: string, width: number, scheme: Scheme): Promise<void> {
  const sheet = await openCombatSheet(p, campaignId, width, 'Magias', 'Conjurar Imobilizar Pessoa');
  await pickSlotIfAsked(sheet);
  await sheet.locator('label.target', { hasText: 'Capitão Goblin' }).click();
  await sheet.locator('label', { hasText: 'Magia Duplicada' }).click();
  const second = sheet.getByRole('group', { name: 'Segundo alvo da Magia Duplicada' });
  await second.locator('label', { hasText: 'Goblin 1' }).click();
  const group = sheet.getByRole('radiogroup', { name: 'Distância de Goblin 1' });
  await whenNew(async () => {
    await expect(group.getByRole('radio', { name: 'Ao alcance' })).toBeChecked();
  });
  await expectScreenPasses(p, `Magia Duplicada sem mapa, a distância do segundo alvo (${scheme}, ${width}px)`);
  await shootTargets(p, 1475, 'teatro-gemea', width, scheme, group, second);
  await whenNew(async () => {
    await group.getByRole('radio', { name: 'Além do alcance' }).click();
    await expect(group.getByRole('radio', { name: 'Além do alcance' })).toBeChecked();
  });
  await shootTargets(p, 1475, 'teatro-gemea-alem', width, scheme, group, second);
}

async function twinnedScreens(browser: Browser, scheme: Scheme): Promise<void> {
  const t = await theatreTable(browser, `Telas da Magia Duplicada ${Date.now()}`, { build: twinnedNael, sheet: twinnedNaelSheet }, false);
  try {
    await t.p.emulateMedia({ colorScheme: scheme });
    await t.m.emulateMedia({ colorScheme: scheme });
    const enc = await startTheatreRPC(t.m, t.table, [
      { characterId: t.table.captainId, count: 1, hidden: false },
      { characterId: t.table.goblinId, count: 2, hidden: false },
    ]);
    await beginTheatreRPC(t.m, t.table, enc, { Nael: 20, 'Capitão Goblin': 5, 'Goblin 1': 4, 'Goblin 2': 3 });
    for (const width of targetsWidths) {
      await twinnedReach(t.p, t.campaignId, width, scheme);
    }
  } finally {
    await t.done();
  }
}

/**
 * #1180: outside a fight, the player picked Toren while the cave let him be seen, then the master moved Toren behind the wall before the
 * cast: the sheet's list is the one it loaded on opening, so the server refuses, and the refusal says why.
 */
async function coverRefused(browser: Browser, scheme: Scheme): Promise<void> {
  if (BEFORE) {
    // After-only: main accepts the cast at a target behind total cover, so there is no refusal to show.
    return;
  }
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste', 'E-mail Não Verificado'] as const).map((user) =>
      browser.newContext({ storageState: authStatePath(user), colorScheme: scheme, viewport: { width: 390, height: 844 }, ...targetsShotScale }),
    ),
  );
  const [m, p, t] = await Promise.all(contexts.map((c) => c.newPage()));
  let campaignId = '';
  try {
    await Promise.all([m.goto('/'), p.goto('/'), t.goto('/')]);
    const table = await tableForFog(m, p, t, `Telas da recusa por cobertura ${Date.now()}`, {
      noFog: true,
      pensantusAt: { col: 6, row: 10 },
      torenAt: { col: 5, row: 10 },
      spells: ['spell:hold-person'],
    });
    campaignId = table.campaignId;
    for (const width of targetsWidths) {
      await moveTo(m, table, table.torenId, 5, 10);
      await sizeTo(p, width);
      await openSessionPage(p, campaignId);
      const sheet = await openCastOf(p, 'Imobilizar Pessoa');
      await pickSlotRadio(sheet, '2º nível');
      await pickTargetOf(sheet, 'Toren');
      await moveTo(m, table, table.torenId, 8, 10);
      await sheet.getByRole('button', { name: /^Conjurar Imobilizar Pessoa em Toren/ }).click();
      const refusal = sheet.getByRole('alert');
      await whenNew(async () => {
        await expect(refusal.getByText('O alvo está atrás de cobertura total.')).toBeVisible();
      });
      await expect(refusal).toBeVisible();
      await expectScreenPasses(p, `Conjurar fora do combate, a recusa por cobertura total (${scheme}, ${width}px)`);
      await shootTargets(p, 1180, 'fora-recusa', width, scheme, refusal);
    }
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(m, campaignId);
    }
    await Promise.all(contexts.map((c) => c.close()));
  }
}

for (const scheme of ['light', 'dark'] as const) {
  const theme = scheme === 'light' ? 'claro' : 'escuro';
  test(
    `a tela da Magia Duplicada em combate sem mapa, no tema ${theme}`,
    { tag: ['@a11y', '@MR-048'] },
    async ({ browser }) => {
      test.setTimeout(420_000);
      await twinnedScreens(browser, scheme);
    },
  );
  test(
    `a recusa por cobertura total fora do combate, no tema ${theme}`,
    { tag: ['@a11y', '@MR-048'] },
    async ({ browser }) => {
      test.setTimeout(420_000);
      await coverRefused(browser, scheme);
    },
  );
}
