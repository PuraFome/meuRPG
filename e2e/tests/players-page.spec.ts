import { expect, type Browser } from '@playwright/test';
import { test } from './diagnostics';

import { adjustVitalsRPC, passTurnsTo, passTurnsToAndWait } from './combat-support';
import { openConversaTable, say } from './conversa-support';
import { openSessionPage, showMasterTab } from './live-session-support';
import { damageCombatantRPC } from './rests-support';
import { askedTable, beamsTable, blockOf, closeQuestion, fireBeam, goblinHits, heightOf, lineOf, nav, stripOf, vexHitsGoblin, vexTable, wizardTable, wizardWolfTable, wolfTable } from './players-page-support';

// The player's own page in a fight (#1920): the table's wait on the tabs away from the fight, what a hit does there and on the
// card, and the mark of the unread lines after a reload.

test('com "Conversa" aberta quando a vez chega, a faixa diz e "Jogar" leva ao combate', { tag: ['@MR-014', '@MR-051'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await vexTable(browser, 'Vez na conversa');
  try {
    await openSessionPage(t.p, t.campaignId);
    await nav(t.p).getByRole('button', { name: /^Conversa/ }).click();
    await passTurnsToAndWait(t.m, t.campaignId, 'Vex', t.p);
    await expect(stripOf(t.p)).toContainText('Sua vez, Vex');
    await stripOf(t.p).getByRole('button', { name: 'Jogar' }).click();
    await expect(nav(t.p).getByRole('button', { name: 'Combate, sua vez' })).toHaveAttribute('aria-current', 'true');
    await expect(t.p.getByRole('heading', { name: 'Sua vez, Vex' })).toBeVisible();
  } finally {
    await t.done().catch(() => undefined);
  }
});

test('uma pergunta fechada sem resposta volta com "Responder", e "Espera você" não é de quem não foi perguntado', { tag: ['@MR-014', '@RN-31', '@RN-35'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await askedTable(browser, 'Pergunta fechada');
  try {
    await closeQuestion(t.p, t.campaignId);
    await openSessionPage(t.ally!.page, t.campaignId);
    await nav(t.p).getByRole('button', { name: /^Conversa/ }).click();
    await expect(stripOf(t.p)).toContainText('Tirou 1');
    await expect(t.ally!.page.getByRole('heading', { name: 'Vez do Pipo' })).toBeVisible();
    await expect(t.ally!.page.getByText('Espera você')).toHaveCount(0);
    await expect(t.ally!.page.getByRole('button', { name: /espera você/ })).toHaveCount(0);
    await stripOf(t.p).getByRole('button', { name: 'Responder' }).click();
    await expect(t.p.getByRole('heading', { name: 'Tirou 1: rolar de novo?' })).toBeVisible();
  } finally {
    await t.done().catch(() => undefined);
  }
});

/** A hit off the turn and on it: the block and the line keep one height before, during and after, at 320 and 390 px.
 * On the own turn the buttons under the line do not move either, once the sentence has left. */
async function checkOneHeight(browser: Browser, turn: 'off' | 'own', temporary: number, who = 'Vex'): Promise<void> {
  const t = await (who === 'Vex' ? vexTable : wizardTable)(browser, `Uma altura ${turn} ${temporary} ${who}`);
  const p = t.p;
  try {
    if (temporary) {
      await adjustVitalsRPC(t.m, t.campaignId, t.table.characterId, { hitPointsTemporary: temporary });
    }
    await p.clock.install();
    await openSessionPage(p, t.campaignId);
    if (turn === 'own') {
      await passTurnsToAndWait(t.m, t.campaignId, who, p);
    }
    const part = turn === 'own' ? lineOf(p) : blockOf(p);
    const heights = async () => {
      const got: number[] = [];
      for (const width of [320, 390]) {
        await p.setViewportSize({ width, height: 844 });
        got.push(await heightOf(part));
      }
      return got;
    };
    const below = async () => {
      const got: number[] = [];
      for (const width of [320, 390]) {
        await p.setViewportSize({ width, height: 844 });
        const move = p.getByRole('button', { name: 'Mover', exact: true });
        await expect(move).toBeVisible();
        got.push(Math.round((await move.boundingBox())!.y - (await part.boundingBox())!.y));
      }
      return got;
    };
    const before = await heights();
    const buttons = turn === 'own' ? await below() : [];
    // The block is 78 px; the rogue's line is one row, a caster's may wrap.
    for (const h of before) {
      expect(turn === 'off' ? h === 78 : who !== 'Vex' || h <= 20, `${h}px`).toBeTruthy();
    }
    await goblinHits(t, 5, who);
    // With fewer points than the hit, the sentence says how many they took.
    await expect(part).toContainText(temporary ? `${temporary < 5 ? `${temporary} ` : ''}nos PV temporários` : 'acertou você');
    expect(await heights()).toEqual(before);
    if (turn === 'own') {
      // The number is never cut: only the end of a long name gives way.
      await expect(part.locator('.short')).toContainText('5 de dano do Goblin 1');
      for (const width of [320, 390]) {
        await p.setViewportSize({ width, height: 844 });
        const cut = await part.locator('.short').evaluate((el) => el.scrollWidth - el.clientWidth);
        expect(cut, `${width}px`).toBeLessThanOrEqual(0);
      }
    } else {
      const box = (await part.boundingBox())!;
      const sentence = (await part.locator('.num--hit').boundingBox())!;
      expect(sentence.y + sentence.height).toBeLessThanOrEqual(box.y + box.height);
    }
    await p.clock.runFor(9_000);
    await expect(part).not.toContainText('acertou você');
    expect(await heights()).toEqual(before);
    if (turn === 'own') {
      expect(await below()).toEqual(buttons);
    }
  } finally {
    await t.done().catch(() => undefined);
  }
}

for (const turn of ['off', 'own'] as const) {
  for (const temporary of [0, 3, 8]) {
    test(`um golpe ${turn === 'off' ? 'fora da vez' : 'na própria vez'} não muda a altura do cartão, ${temporary === 3 ? 'com o último dos' : temporary ? 'com' : 'sem'} PV temporários`, { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
      test.setTimeout(180_000);
      await checkOneHeight(browser, turn, temporary);
    });
  }
  for (const temporary of [3, 8]) {
    test(`um golpe ${turn === 'off' ? 'fora da vez' : 'na própria vez'} não muda a altura do cartão de quem conjura, ${temporary === 3 ? 'com o último dos' : 'com'} PV temporários`, { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
      test.setTimeout(180_000);
      await checkOneHeight(browser, turn, temporary, 'Pensantus');
    });
  }
}

for (const [level, levels] of [[9, 5], [17, 9]]) {
  test(`com ${levels} níveis de espaço, nada sai do cartão fora da vez`, { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await wizardTable(browser, `Espaços ${levels}`, level);
    try {
      await adjustVitalsRPC(t.m, t.campaignId, t.table.characterId, { hitPointsTemporary: 8 });
      await openSessionPage(t.p, t.campaignId);
      const block = blockOf(t.p);
      for (const width of [320, 390]) {
        await t.p.setViewportSize({ width, height: 844 });
        expect(await heightOf(block)).toBe(78);
        const outside = await block.evaluate((el) => {
          const box = el.getBoundingClientRect();
          return [...el.querySelectorAll('.num, .slot')].filter((part) => {
            const r = part.getBoundingClientRect();
            return r.right > box.right + 1 || r.top < box.top - 1 || r.bottom > box.bottom + 1;
          }).length;
        });
        expect(outside, `${width}px`).toBe(0);
      }
    } finally {
      await t.done().catch(() => undefined);
    }
  });
}

for (const who of ['Vex', 'Maximiliana Ventoescurano']) {
  for (const width of [320, 390]) {
    test(`um golpe em ${who} com a aba da criatura aberta é dito na linha com o seu nome, sem mexer na tela, a ${width} px`, { tag: ['@MR-014', '@MR-037', '@RN-02'] }, async ({ browser }) => {
      test.setTimeout(180_000);
      const t = await wolfTable(browser, 'Golpe na aba do lobo', { playerWidth: width }, who);
      const p = t.p;
      try {
        await p.clock.install();
        await openSessionPage(p, t.campaignId);
        await passTurnsToAndWait(t.m, t.campaignId, 'Lobo Cinzento', p);
        const creature = p.locator('app-creature-hero');
        await expect(creature).toBeVisible();
        // The wolf's turn passes, and the page rests on its tab.
        await passTurnsToAndWait(t.m, t.campaignId, 'Goblin 2', p);
        const line = lineOf(p);
        const name = p.getByTestId('numbers-of');
        await expect(line).toContainText('PV 24 de 24');
        await expect(creature).toBeVisible();
        await expect(name).toHaveText(who);
        // The name over the row, and the row under the creature's card: where each stands, and its size.
        const place = async () => {
          const top = (await creature.boundingBox())!.y;
          const [over, row] = [(await name.boundingBox())!, (await line.boundingBox())!];
          expect(row.y, 'the name stands right over the numbers').toBeGreaterThanOrEqual(over.y + over.height);
          expect(row.y - over.y - over.height).toBeLessThanOrEqual(4);
          expect(over.height, 'the name is one line').toBeLessThan(24);
          expect(over.x + over.width, 'the name stays on the screen').toBeLessThanOrEqual(width);
          return [over.y - top, over.height, row.y - top, row.height, row.width].map(Math.round);
        };
        const before = await place();
        await goblinHits(t, 5, who);
        await expect(line).toContainText('O Goblin 1 acertou você');
        await expect(line).toContainText('PV 19 de 24');
        await expect(name).toHaveText(who);
        expect(await place()).toEqual(before);
        await p.clock.runFor(9_000);
        await expect(line).not.toContainText('acertou você');
        await expect(name).toHaveText(who);
        expect(await place()).toEqual(before);
        await adjustVitalsRPC(t.m, t.campaignId, t.table.characterId, { hitPointsCurrent: 15 });
        await expect(line).toContainText('O mestre ajustou os seus PV.');
        await expect(line).toContainText('PV 15 de 24');
        await expect(name).toHaveText(who);
        expect(await place()).toEqual(before);
      } finally {
        await t.done().catch(() => undefined);
      }
    });
  }
}

/** Where the character's numbers are drawn: off the turn, on it, and under the card of a creature of theirs. */
test('PV temporários que o mestre dá e tira não mudam a altura do cartão dos pontos de vida', { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
  test.setTimeout(120_000);
  const t = await vexTable(browser, 'Cartão parado');
  try {
    await openSessionPage(t.p, t.campaignId);
    const card = t.p.locator('app-player-vitals .top--compact').filter({ visible: true });
    const heights = async () => {
      const got: number[] = [];
      for (const width of [320, 390, 1280]) {
        await t.p.setViewportSize({ width, height: 844 });
        got.push(await heightOf(card));
      }
      return got;
    };
    const before = await heights();
    for (const temporary of [8, 0]) {
      await adjustVitalsRPC(t.m, t.campaignId, t.table.characterId, { hitPointsTemporary: temporary });
      await expect(card.getByText(/\+\d+ temporários/)).toHaveCount(temporary ? 1 : 0);
      expect(await heights(), `com ${temporary} temporários`).toEqual(before);
    }
  } finally {
    await t.done().catch(() => undefined);
  }
});

const PLACES = { 'fora da vez': blockOf, 'na própria vez': lineOf, 'com a aba da criatura aberta': lineOf } as const;
const TURNS = { 'fora da vez': [], 'na própria vez': ['Pensantus'], 'com a aba da criatura aberta': ['Lobo Cinzento', 'Goblin 2'] } as const;

for (const where of Object.keys(PLACES) as (keyof typeof PLACES)[]) {
  test(`PV temporários que o mestre dá e tira não mexem nos números de quem conjura, ${where}`, { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await (where === 'com a aba da criatura aberta' ? wizardWolfTable : wizardTable)(browser, 'Números parados');
    const p = t.p;
    try {
      await p.clock.install();
      await openSessionPage(p, t.campaignId);
      for (const turn of TURNS[where]) {
        await passTurnsToAndWait(t.m, t.campaignId, turn, p);
      }
      const row = PLACES[where](p);
      await expect(row).toContainText('CA 13');
      // The row in its card, its height, and where the hit points stand in it.
      const place = async () => {
        const got: number[] = [];
        for (const width of [320, 390]) {
          await p.setViewportSize({ width, height: 844 });
          got.push(...(await row.evaluate((el) => {
            const [box, pv, card] = [el, el.querySelector('.num--pv')!, el.parentElement!].map((part) => part.getBoundingClientRect());
            return [box.y - card.y, box.height, card.height, pv.x - box.x, pv.y - box.y].map(Math.round);
          })));
        }
        return got;
      };
      // The card is still filling while two reads in a row differ.
      let before = await place();
      await expect
        .poll(async () => {
          const last = before;
          before = await place();
          return before.join() === last.join();
        })
        .toBe(true);
      const adjust = async (temporary: number) => {
        await adjustVitalsRPC(t.m, t.campaignId, t.table.characterId, { hitPointsTemporary: temporary });
        await expect(row).toContainText('O mestre ajustou os seus PV.');
        expect(await place(), `a correção para ${temporary}`).toEqual(before);
        await p.clock.runFor(9_000);
        await expect(row).not.toContainText('O mestre ajustou');
      };
      await adjust(8);
      await expect(row).toContainText('+8 temporários');
      expect(await place(), 'com 8 temporários').toEqual(before);
      await goblinHits(t, 5, 'Pensantus');
      await expect(row).toContainText('acertou você');
      expect(await place(), 'durante o golpe').toEqual(before);
      await p.clock.runFor(9_000);
      await expect(row).toContainText('+3 temporários');
      expect(await place(), 'depois do golpe').toEqual(before);
      await adjust(0);
      await expect(row).not.toContainText('temporários');
      expect(await place(), 'sem temporários').toEqual(before);
    } finally {
      await t.done().catch(() => undefined);
    }
  });
}

test('um golpe lido em "Conversa" aparece na faixa', { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await vexTable(browser, 'Golpe na conversa');
  try {
    await openSessionPage(t.p, t.campaignId);
    await nav(t.p).getByRole('button', { name: /^Conversa/ }).click();
    await goblinHits(t);
    await expect(stripOf(t.p)).toContainText('O Goblin 1 acertou você');
    await expect(stripOf(t.p)).toContainText('Restam 19 de 24');
  } finally {
    await t.done().catch(() => undefined);
  }
});

test('a contagem das mensagens não lidas continua depois de recarregar', { tag: ['@MR-051'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await openConversaTable(browser, `Marca do jogador ${Date.now()}`, { width: 390 });
  try {
    const p = t.pensantus;
    await nav(p).getByRole('button', { name: /^Conversa/ }).click();
    await p.getByRole('button', { name: 'Voltar à sessão' }).click();
    await nav(t.master).getByRole('button', { name: /^Conversa/ }).click();
    await say(t.master, 'A porta range.');
    await say(t.master, 'Alguém desce a escada.');
    const unread = nav(p).getByRole('button', { name: 'Conversa 2, 2 mensagens novas' });
    await expect(unread).toBeVisible();
    await p.reload();
    await expect(unread).toBeVisible();
  } finally {
    await t.close();
  }
});

test('a contagem continua depois de trocar de aba no endereço (?vista=) e recarregar', { tag: ['@MR-051'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await openConversaTable(browser, `Marca do mestre ${Date.now()}`, { width: 390 });
  try {
    const m = t.master;
    await nav(m).getByRole('button', { name: /^Conversa/ }).click();
    await m.getByRole('button', { name: 'Voltar à sessão' }).click();
    await nav(t.pensantus).getByRole('button', { name: /^Conversa/ }).click();
    await say(t.pensantus, 'Eu escuto atrás da porta.');
    const unread = nav(m).getByRole('button', { name: 'Conversa 1, 1 mensagem nova' });
    await expect(unread).toBeVisible();
    await showMasterTab(m, 'grupo');
    await expect(m).toHaveURL(/vista=grupo/);
    await m.reload();
    await expect(unread).toBeVisible();
  } finally {
    await t.close();
  }
});

test('de 1024 px para cima o cartão fora da vez tem uma linha só, e o golpe na própria vez toma o lugar de "Em seguida"', { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await vexTable(browser, 'Golpe no computador', { playerWidth: 1280 });
  try {
    await openSessionPage(t.p, t.campaignId);
    const block = blockOf(t.p);
    const before = await heightOf(block);
    expect(before).toBeLessThanOrEqual(20);
    await goblinHits(t);
    await expect(block).toContainText('acertou você');
    expect(await heightOf(block)).toBe(before);
    await passTurnsToAndWait(t.m, t.campaignId, 'Vex', t.p);
    const bar = t.p.getByRole('region', { name: 'Vez no combate' });
    await expect(bar).toContainText('Em seguida:');
    // A correction of the master's says itself in the same place.
    await adjustVitalsRPC(t.m, t.campaignId, t.table.characterId, { hitPointsCurrent: 15 });
    await expect(bar).toContainText('O mestre ajustou os seus PV.');
    await expect(bar).not.toContainText('Em seguida:');
    // One made on the character in the fight says it again, once the first one left.
    await expect(bar).toContainText('Em seguida:', { timeout: 15_000 });
    await damageCombatantRPC(t.m, t.campaignId, 'Vex', 2);
    await expect(bar).toContainText('O mestre ajustou os seus PV.');
  } finally {
    await t.done().catch(() => undefined);
  }
});

for (const width of [390, 1280]) {
  test(`um dano por rolar fica dito junto de "Encerrar turno", e "Rolar o dano" abre a folha, em ${width}px`, { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
    test.setTimeout(180_000);
    const t = await vexTable(browser, 'Motivo junto do botão', { playerWidth: width });
    try {
      await passTurnsTo(t.m, t.campaignId, 'Vex');
      await vexHitsGoblin(t);
      await openSessionPage(t.p, t.campaignId);
      await expect(t.p.getByRole('dialog')).toHaveCount(0);
      const end = t.p.getByRole('button', { name: 'Encerrar turno' });
      await expect(end).toHaveAttribute('aria-disabled', 'true');
      await expect(end).toHaveAccessibleDescription(/Falta rolar o dano:.*em Goblin 1\./);
      await t.p.getByRole('button', { name: 'Rolar o dano' }).click();
      await expect(t.p.getByRole('dialog')).toBeVisible();
    } finally {
      await t.done().catch(() => undefined);
    }
  });
}

test('depois do último raio nenhum raio sobra, e encerrar com um empurrão por decidir diz o nome dele e leva até o cartão', { tag: ['@MR-014', '@RN-02'] }, async ({ browser }) => {
  test.setTimeout(120_000);
  const t = await beamsTable(browser, 'Empurrão por decidir');
  const p = t.p;
  try {
    await openSessionPage(p, t.campaignId);
    await fireBeam(p, 19);
    const first = p.getByTestId('hit-rider').getByRole('button').first();
    await expect(first, 'a ficha fechou com um empurrão por decidir').toBeFocused();
    await expect(p.getByText('Rajada Mística: 1 raio restante')).toBeVisible();
    await fireBeam(p, 2);
    await expect(p.getByText(/raios? restantes?/)).toHaveCount(0);
    await p.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    await p.getByRole('button', { name: 'Encerrar turno' }).click();
    const question = p.getByRole('alertdialog');
    await expect(question).toContainText(/Falta decidir: .*Explosão Repulsiva em Capitão Goblin\. Encerrar mesmo\?/);
    await expect(question).not.toContainText('raio');
    await expect(question.getByRole('button', { name: 'Decidir' })).toBeFocused();
    await p.keyboard.press('Enter');
    await expect(question).toHaveCount(0);
    await expect(first).toBeFocused();
    await expect(first).toBeInViewport({ ratio: 1 });
    // The whole card, clear of the page's top bar.
    const bar = (await p.locator('.app-bar').boundingBox())!;
    expect((await p.getByTestId('hit-rider').boundingBox())!.y).toBeGreaterThanOrEqual(bar.y + bar.height);
  } finally {
    await t.done().catch(() => undefined);
  }
});
