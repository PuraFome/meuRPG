import { expect, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';

import { combatRPC } from './combat-support';
import { openSessionPage } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { openActionTab, viaTargetList } from './support';
import { turnTable } from './turn-table-support';

// The turn's options as they are read again (`GetTurnOptions`): what was read before the last change is never an answer.

const OPTIONS = '**/meurpg.play.v1.CombatService/GetTurnOptions';
const READING = 'Lendo as suas opções…';

test('uma ficha de ataque aberta logo depois de um movimento pede os d20 da casa nova', { tag: ['@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, p, campaignId, encounter, done } = await turnTable(browser, 'Ficha após o movimento', { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 });
  try {
    const moveTo = (col: number, row: number) =>
      combatRPC(m, 'MoveCombatant', { campaignId, encounterId: encounter.id, combatantId: encounter.combatants.find((c) => c.label === 'Pensantus')!.id, col, row });
    // Away from Goblin 1 first. Coming next to it provokes nothing, leaving its reach would open an attack on the player.
    const away = await moveTo(3, 9);
    await openSessionPage(p, campaignId);
    await waitForEncounterRevision(p, away);
    await openActionTab(p, 'Ataques');

    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => (release = resolve));
    await p.route(OPTIONS, async (route) => {
      await gate;
      await route.continue();
    });
    // Next to it, while the options of the new square are held: a ranged attack has disadvantage, two d20.
    // A move alone brings the page no new revision: its question for the options says that it has the new square.
    await Promise.all([p.waitForRequest(OPTIONS), moveTo(8, 9)]);
    await p.getByRole('region', { name: 'O que você pode fazer' }).getByRole('button', { name: /^Atacar com Raio de Fogo/ }).click();
    const sheet = p.getByRole('dialog', { name: /Atacar com Raio de Fogo/ });
    await viaTargetList(p, sheet);
    await sheet.locator('label', { hasText: 'Goblin 1' }).click();
    await expect(sheet.getByText(READING)).toBeVisible();

    release();
    await expect(sheet.getByText(READING)).toHaveCount(0);
    await sheet.getByRole('button', { name: 'Digitar o resultado' }).click();
    await sheet.getByLabel('Primeiro d20').fill('12');
    await sheet.getByLabel('Segundo d20').fill('9');
    await sheet.getByRole('button', { name: /^Confirmar/ }).click();
    // The server takes the pair: the sheet tells what the attack did.
    await expect(sheet.getByText(/Acertou|Crítico|Errou/).first()).toBeVisible();
  } finally {
    await done();
  }
});

test('na troca de vez com a leitura falhando, a página diz que está lendo e não que não é a sua vez', { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, p, campaignId, encounter, done } = await turnTable(browser, 'Troca de vez sem resposta', { 'Capitão Goblin': 20, Pensantus: 15, 'Goblin 1': 5, 'Goblin 2': 4 });
  try {
    // The options of the NPC's turn are on the page before the reads fail: they are the old ones that must not be shown.
    const first = p.waitForResponse((r) => r.url().endsWith('/GetTurnOptions') && r.ok());
    await openSessionPage(p, campaignId);
    await (await first).finished();
    await expect(p.getByRole('heading', { name: /Capitão Goblin/ }).first()).toBeVisible();
    await p.route(OPTIONS, (route) => route.abort('failed'));
    await waitForEncounterRevision(p, await combatRPC(m, 'EndTurn', { campaignId, encounterId: encounter.id, expectedCombatantId: encounter.currentCombatantId }));

    await expect(p.getByRole('heading', { name: 'Sua vez, Pensantus' })).toBeVisible();
    await expect(p.getByRole('complementary', { name: 'Ações' }).getByText(READING)).toBeVisible();
    await expect(p.locator('app-move-row').getByText(READING)).toBeVisible();
    await expect(p.getByText('Não é a sua vez')).toHaveCount(0);

    // The network answers again: the failed read is asked again by itself.
    await p.unroute(OPTIONS);
    await openActionTab(p, 'Ataques');
    await expect(p.getByRole('button', { name: /^Atacar com Raio de Fogo/ })).toBeEnabled();
    await expect(p.getByText('Não é a sua vez')).toHaveCount(0);
  } finally {
    await done();
  }
});

const FACES = { Pensantus: 20, 'Capitão Goblin': 15, 'Goblin 1': 5, 'Goblin 2': 4 };

/** Holds every read of the options until the function it answers is called. */
async function holdOptions(p: Page): Promise<() => void> {
  let release: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => (release = resolve));
  await p.route(OPTIONS, async (route) => {
    await gate;
    await route.continue();
  });
  return release;
}

test('o alvo tocado no mapa sai da escolha quando o passo o deixa fora de alcance, e a barra diz isso', { tag: ['@MR-012'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  // Goblin 2 stands 60 ft from Pensantus, the last square a thrown dagger reaches.
  const at: Record<string, [number, number]> = { 'Capitão Goblin': [11, 5], 'Goblin 1': [9, 9], 'Goblin 2': [17, 8] };
  const { m, p, campaignId, encounter, done } = await turnTable(browser, 'Passo antes do toque', FACES, at);
  try {
    const bar = p.getByRole('region', { name: 'Escolha do alvo' });
    const confirm = bar.getByRole('button', { name: 'Confirmar' });
    const ring = (who: string) => p.getByRole('button', { name: new RegExp(`^Escolher ${who}`) });
    await openSessionPage(p, campaignId);
    await openActionTab(p, 'Ataques');
    await p.getByRole('button', { name: 'Atacar com Adaga' }).click();
    await ring('Goblin 2').click();
    await expect(confirm).toBeEnabled();

    const release = await holdOptions(p);
    const id = encounter.combatants.find((c) => c.label === 'Pensantus')!.id;
    await Promise.all([p.waitForRequest(OPTIONS), combatRPC(m, 'MoveCombatant', { campaignId, encounterId: encounter.id, combatantId: id, col: 2, row: 8 })]);
    // The old list is not an answer: the bar says it reads, no creature is offered and nothing is confirmed.
    await expect(bar).toContainText(READING);
    await expect(confirm).toHaveAttribute('aria-disabled', 'true');
    await expect(ring('Goblin 1')).toHaveCount(0);

    release();
    await expect(bar).toContainText('O alvo escolhido não pode mais ser escolhido. Escolha outro.');
    await expect(confirm).toHaveAttribute('aria-disabled', 'true');
    await expect(ring('Goblin 2')).toHaveCount(0);
    await ring('Goblin 1').click();
    await confirm.click();
    await expect(p.getByRole('dialog', { name: 'Atacar com Adaga' }).locator('.chosen')).toContainText('Goblin 1');
  } finally {
    await done();
  }
});

for (const width of [390, 1280]) {
  test(`a leitura das opções não tira do lugar o primeiro alvo, "Rolar no app" nem "Fechar" em ${width} px`, { tag: ['@MR-012', '@RNF-07'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const { m, p, campaignId, encounter, done } = await turnTable(browser, `Leitura parada ${width}`, FACES);
    try {
      await p.setViewportSize({ width, height: 844 });
      await openSessionPage(p, campaignId);
      await openActionTab(p, 'Ataques');
      await p.getByRole('button', { name: /^Atacar com Raio de Fogo/ }).click();
      const sheet = p.getByRole('dialog', { name: /Atacar com Raio de Fogo/ });
      await viaTargetList(p, sheet);
      // Goblin 2 takes one step: the options are read again and the sheet's own words stay the same.
      const id = encounter.combatants.find((c) => c.label === 'Goblin 2')!.id;
      const place = async (what: Locator) => {
        await expect(what).toBeVisible();
        return p.evaluate(async (el) => {
          // The sheet slides in: its place counts once it stands still.
          await Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined)));
          const box = (el as Element).getBoundingClientRect();
          return [box.top, box.left, box.height].map(Math.round);
        }, await what.elementHandle());
      };
      // On a phone the sheet hangs from the bottom: what a line pushes there is what stands above it, "Fechar" with it.
      const close = sheet.getByRole('button', { name: 'Fechar' });
      const places = async (what: Locator) => [await place(what), await place(close)];
      /** The same place before the read, while it is held and once it ended. */
      const stays = async (what: Locator, col: number) => {
        await expect(sheet.getByText(READING)).toHaveCount(0);
        const before = await places(what);
        const release = await holdOptions(p);
        await Promise.all([p.waitForRequest(OPTIONS), combatRPC(m, 'MoveCombatant', { campaignId, encounterId: encounter.id, combatantId: id, col, row: 10 })]);
        await expect(sheet.getByText(READING)).toBeVisible();
        expect(await places(what)).toEqual(before);
        release();
        await expect(sheet.getByText(READING)).toHaveCount(0);
        expect(await places(what)).toEqual(before);
        await p.unroute(OPTIONS);
      };
      await stays(sheet.locator('label.target').first(), 15);
      await sheet.locator('label', { hasText: 'Capitão Goblin' }).click();
      await stays(sheet.getByRole('button', { name: 'Rolar no app' }), 14);
    } finally {
      await done();
    }
  });
}

for (const width of [390, 1280]) {
  test(`com o alvo tocado no mapa, a leitura das opções não troca nem move os botões da escolha em ${width} px`, { tag: ['@MR-012', '@RNF-07'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const { m, p, campaignId, encounter, done } = await turnTable(browser, `Escolha parada ${width}`, FACES);
    try {
      await p.setViewportSize({ width, height: 844 });
      await openSessionPage(p, campaignId);
      await openActionTab(p, 'Ataques');
      await p.getByRole('button', { name: 'Atacar com Adaga' }).click();
      await p.getByRole('button', { name: /^Escolher Goblin 1/ }).click();
      const bar = p.getByRole('region', { name: 'Escolha do alvo' });
      const confirm = bar.getByRole('button', { name: 'Confirmar' });
      await expect(confirm).toBeEnabled();
      const places = () =>
        bar.getByRole('button').evaluateAll((all) =>
          all.map((el) => {
            const box = el.getBoundingClientRect();
            return [el.textContent, Math.round(box.top - all[0].closest('section')!.getBoundingClientRect().top), Math.round(box.left), Math.round(box.height)];
          }),
        );
      const before = await places();
      const release = await holdOptions(p);
      const id = encounter.combatants.find((c) => c.label === 'Goblin 2')!.id;
      await Promise.all([p.waitForRequest(OPTIONS), combatRPC(m, 'MoveCombatant', { campaignId, encounterId: encounter.id, combatantId: id, col: 15, row: 10 })]);
      await expect(bar).toContainText(READING);
      await expect(confirm).toHaveAttribute('aria-disabled', 'true');
      expect(await places()).toEqual(before);
      release();
      await expect(confirm).toBeEnabled();
      expect(await places()).toEqual(before);
    } finally {
      await done();
    }
  });
}

for (const width of [390, 1280]) {
  test(`no cartão do mestre, a leitura das opções guarda os d20 digitados e não tira nada do lugar em ${width} px`, { tag: ['@MR-012', '@RNF-07'] }, async ({ browser }) => {
    test.setTimeout(240_000);
    const { m, campaignId, encounter, done } = await turnTable(browser, `Cartão parado ${width}`, { ...FACES, Pensantus: 15, 'Capitão Goblin': 20 });
    try {
      await m.setViewportSize({ width, height: 844 });
      await openSessionPage(m, campaignId);
      const card = m.getByRole('region', { name: /^(Ações do|Vez do) Capitão Goblin$/ });
      await card.getByRole('combobox', { name: 'Alvo' }).click();
      await m.getByRole('option', { name: /Pensantus/ }).click();
      await card.getByRole('button', { name: /^Como rolar o d20/ }).click();
      await card.getByRole('radiogroup', { name: 'Como rolar o d20' }).getByText('Vantagem', { exact: true }).click();
      await card.getByLabel('Motivo').fill('Terreno alto');
      await card.getByRole('button', { name: 'Digitar o resultado' }).click();
      const form = card.getByRole('form', { name: 'Resultado dos dados físicos' });
      const dice = form.getByRole('textbox');
      await dice.nth(0).fill('12');
      await dice.nth(1).fill('7');
      const confirm = form.locator('button[type=submit]');
      await expect(confirm).toBeEnabled();
      /** What can be pressed in the form: its place in the card, and its words but for the button the read turns off. */
      const places = () =>
        form.locator('input, button').evaluateAll((all) =>
          all.map((el) => {
            const box = el.getBoundingClientRect();
            const top = box.top - el.closest('app-npc-card')!.getBoundingClientRect().top;
            return [el.matches('[type=submit]') ? '' : el.textContent?.trim(), Math.round(top), Math.round(box.left), Math.round(box.height)];
          }),
        );
      const before = await places();
      const release = await holdOptions(m);
      const id = encounter.combatants.find((c) => c.label === 'Goblin 2')!.id;
      await Promise.all([m.waitForRequest(OPTIONS), combatRPC(m, 'MoveCombatant', { campaignId, encounterId: encounter.id, combatantId: id, col: 15, row: 10 })]);
      await expect(confirm).toBeDisabled();
      await expect(confirm).toHaveText('Lendo as opções…');
      expect(await places()).toEqual(before);
      release();
      await expect(confirm).toBeEnabled();
      await expect(dice.nth(0)).toHaveValue('12');
      await expect(dice.nth(1)).toHaveValue('7');
      await expect(card.getByLabel('Motivo')).toHaveValue('Terreno alto');
      expect(await places()).toEqual(before);
    } finally {
      await done();
    }
  });
}
