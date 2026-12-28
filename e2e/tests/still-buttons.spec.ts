import { expect, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { beginAttackCombatRPC, combatRPC, pensantusCasting, tableForCombat, torenSheet } from './combat-support';
import { createEntryRPC, giveFeatRPC } from './content-support';
import { endSessionOf, haloFeatBody, haloSquares } from './feature-use-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { newSignedInContext } from './support';
import { beginTheatreRPC, startTheatreRPC, theatreTable } from './theatre-support';

// What is under the finger stays there: a press lands on what the person saw when they pressed.

const OPTIONS = '**/meurpg.play.v1.CombatService/GetTurnOptions';

test('dois toques seguidos no alvo escolhem o alvo e não a desvantagem', { tag: ['@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const t = await theatreTable(browser, 'Dois toques no alvo', { sheet: torenSheet });
  const { m, p, campaignId } = t;
  try {
    const enc = await startTheatreRPC(m, t.table, [{ characterId: t.table.goblinId, count: 4, hidden: false }]);
    await beginTheatreRPC(m, t.table, enc, { Toren: 20, 'Goblin 1': 4, 'Goblin 2': 3, 'Goblin 3': 2, 'Goblin 4': 1 });
    await openSessionPage(p, campaignId);
    for (const width of [390, 1280]) {
      await p.setViewportSize({ width, height: 900 });
      await p.getByRole('button', { name: 'Atacar com Espada longa' }).first().click();
      const sheet = p.getByRole('dialog', { name: /Atacar com Espada longa/ });
      const targets = sheet.getByRole('radiogroup').locator('label', { hasText: /Goblin \d/ });
      await expect(targets).toHaveCount(4);
      await expect.poll(() => settled(sheet)).toBe(true);
      for (const { x, y } of await Promise.all((await targets.all()).map(centre))) {
        const mode = sheet.getByRole('radiogroup', { name: 'Como rolar o d20' });
        await p.mouse.click(x, y);
        await expect(mode).toBeVisible();
        // The second tap of the same gesture, on what took the list's place.
        await p.mouse.down({ clickCount: 2 });
        await p.mouse.up({ clickCount: 2 });
        await expect(mode.getByRole('radio', { checked: true })).toHaveAccessibleName(/^Normal/);
        await sheet.getByRole('button', { name: 'Trocar', exact: true }).first().click();
        await expect(targets).toHaveCount(4);
      }
      await sheet.getByRole('button', { name: 'Fechar', exact: true }).first().click();
      await expect(sheet).toHaveCount(0);
    }
  } finally {
    await t.done();
  }
});

for (const answer of [
  { width: 390, height: 844, targets: 14, name: 'uma lista longa' },
  { width: 1280, height: 900, targets: 14, name: 'uma lista longa' },
  { width: 1280, height: 900, targets: 0, name: 'uma lista vazia' },
]) {
  test(`os botões da janela de uma característica não andam quando chega ${answer.name} (${answer.width} px)`, { tag: ['@MR-014', '@RN-19'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
    const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: answer.width, height: answer.height } });
    const m = await master.newPage();
    const p = await player.newPage();
    let campaignId = '';
    try {
      await m.goto('/');
      await p.goto('/');
      const table = await tableForCombat(m, p, `Botões parados ${answer.width} ${Date.now()}`, true, true, { sheet: pensantusCasting });
      campaignId = table.campaignId;
      await giveFeatRPC(m, campaignId, table.characterId, await createEntryRPC(m, campaignId, 'tableFeat', haloFeatBody()));
      const begun = await beginAttackCombatRPC(m, table, { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 }, haloSquares);
      await openSessionPage(p, campaignId);
      await expect(p.getByRole('heading', { name: 'Sua vez, Pensantus' })).toBeVisible();

      const release = await holdTargets(p, answer.targets);
      const after = await combatRPC(m, 'EndTurn', { campaignId, encounterId: begun.id, expectedCombatantId: begun.currentCombatantId, discardPendingDamage: true });
      await waitForEncounterRevision(p, after);
      const prompt = p.getByRole('alertdialog', { name: /Halo de esporos/ });
      await expect(prompt.getByText('Lendo quem está ao alcance…')).toBeVisible();
      const no = prompt.getByRole('button', { name: 'Não usar' });
      await expect.poll(() => settled(no)).toBe(true);
      const before = await centre(no);

      release();
      await expect(prompt.getByText('Lendo quem está ao alcance…')).toHaveCount(0);
      await expect(prompt.getByRole('radio')).toHaveCount(answer.targets);
      expect(await centre(no)).toEqual(before);
      await p.mouse.click(before.x, before.y);
      await expect(prompt).toHaveCount(0);
    } finally {
      await p.unrouteAll({ behavior: 'ignoreErrors' });
      await endSessionOf(m, campaignId);
      await master.close();
      await player.close();
    }
  });
}

async function centre(l: Locator): Promise<{ x: number; y: number }> {
  const b = (await l.boundingBox())!;
  return { x: Math.round(b.x + b.width / 2), y: Math.round(b.y + b.height / 2) };
}

/** The sheet's own entrance is over: nothing around the button is still animating. */
const settled = (l: Locator) => l.evaluate(() => document.getAnimations().every((a) => a.playState !== 'running'));

/** Holds the page's options until released, then answers with `count` targets for the feature. */
async function holdTargets(p: Page, count: number): Promise<() => void> {
  let release: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => (release = resolve));
  await p.route(OPTIONS, async (route) => {
    await gate;
    const response = await route.fetch();
    const body = await response.json();
    for (const f of body.featureTargets ?? []) {
      const [one] = f.targets ?? [];
      f.targets = one ? Array.from({ length: count }, (_, i) => ({ ...one, combatantId: i ? `${one.combatantId}-${i}` : one.combatantId, label: i ? `${one.label} ${i}` : one.label })) : [];
    }
    await route.fulfill({ response, json: body });
  });
  return release;
}
