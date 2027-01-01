import { expect, type Browser, type BrowserContextOptions, type Locator, type Page } from '@playwright/test';

import { expectScreenPasses } from './a11y-support';
import { combatRPC, getEncounterRPC, tableForCombat, toren, torenSheet } from './combat-support';
import { endOpenSessionRPC } from './live-session-support';
import { openNpcCard } from './npc-spells-support';
import { createCreatureNpcRPC } from './rests-support';
import { waitForEncounterRevision } from './revision-support';
import { callRPC, characterRpcBody, createCharacterRPC, newSignedInContext, signIn, type CharacterBuild } from './support';
import { beginTheatreRPC, secondPlayer, startTheatreRPC } from './theatre-support';

// One card for one roll of damage (MR-014, RN-02, ADR-0017): an SRD Mage ("Arcanista") casts Bola de Fogo, in a fight without a map,
// on three player's characters, one of them a tiefling, who resists fire. A spec or a picture script stages it here.

export interface OneRoll {
  /** The master's page, on the card of the caster. */
  m: Page;
  campaignId: string;
  /** The card of the roll, before it and after it. */
  card: Locator;
  done: () => Promise<void>;
}

const asmodea: CharacterBuild = { ...toren, name: 'Asmodea', raceKey: 'race:tiefling', race: 'Tiefling' };
const brisa: CharacterBuild = { ...toren, name: 'Brisa' };

/**
 * A third player at the table, who only makes a character. `Sessões Teste` has no saved session, and `sessions.spec.ts` ends the
 * account's other sessions: this one lives only while the character is made.
 */
async function thirdCharacter(browser: Browser, master: Page, campaignId: string): Promise<void> {
  const context = await browser.newContext();
  const page = await context.newPage();
  await signIn(page, 'Sessões Teste', '/');
  const invite = await callRPC(master, 'meurpg.campaigns.v1.CampaignService/CreateInvite', { campaignId, maxUses: 1, expiresIn: '3600s' });
  expect(invite.ok(), await invite.text()).toBeTruthy();
  const joined = await callRPC(page, 'meurpg.campaigns.v1.CampaignService/AcceptInvite', { token: (await invite.json()).token });
  expect(joined.ok(), await joined.text()).toBeTruthy();
  const body = characterRpcBody('PLAYER', brisa) as { sheet: { full: object } };
  body.sheet.full = { ...body.sheet.full, ...torenSheet };
  const made = await createCharacterRPC(page, campaignId, body);
  expect(made.ok(), await made.text()).toBeTruthy();
  await context.close();
}

/** The cast made and its damage waiting for the roll, with the master's page on it. */
export async function castOnThree(browser: Browser, options: BrowserContextOptions): Promise<OneRoll> {
  const master = await newSignedInContext(browser, 'Mestre Teste', options);
  const player = await newSignedInContext(browser, 'Jogador Teste', {});
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `Um cartão por rolagem ${Date.now()}`, false);
  const { campaignId } = table;
  const second = await secondPlayer(browser, m, campaignId, asmodea, torenSheet);
  await second.close();
  await thirdCharacter(browser, m, campaignId);
  const mage = await createCreatureNpcRPC(m, campaignId, 'monster:mage', 'Arcanista');
  const started = await startTheatreRPC(m, table, [{ characterId: mage, count: 1, hidden: false }]);
  await beginTheatreRPC(m, table, started, { Arcanista: 20, Pensantus: 10, Asmodea: 8, Brisa: 6 });
  const enc = await getEncounterRPC(m, campaignId);
  const id = (label: string) => enc.combatants.find((c) => c.label === label)!.id;
  const cast = await combatRPC(m, 'CastSpell', {
    campaignId,
    encounterId: enc.id,
    casterId: id('Arcanista'),
    spellKey: 'spell:fireball',
    slot: { level: 3 },
    targets: ['Pensantus', 'Asmodea', 'Brisa'].map((label) => ({ combatantId: id(label) })),
  });
  await waitForEncounterRevision(m, cast);
  await openNpcCard(m, campaignId, 'Arcanista');
  return {
    m,
    campaignId,
    card: m.getByRole('group', { name: /^Dano de fogo: Bola de Fogo/ }),
    done: async () => {
      await endOpenSessionRPC(m, campaignId);
      await master.close();
      await player.close();
    },
  };
}

/** The states of the card of one roll, each through the accessibility check: before the roll, after it, a row's menu open, one done. */
export async function scanOneRoll(browser: Browser, colorScheme: 'light' | 'dark', width: number): Promise<void> {
  const { m, card, done } = await castOnThree(browser, { viewport: { width, height: width < 768 ? 844 : 900 }, colorScheme });
  const where = `(${colorScheme}, ${width}px)`;
  try {
    await expect(card).toContainText('uma rolagem só, para os 3');
    await expectScreenPasses(m, `Um cartão por rolagem, antes de rolar ${where}`);
    await card.getByRole('button', { name: 'Rolar dano' }).click();
    await expect(card.getByRole('button', { name: 'Aplicar nos 3' })).toBeVisible();
    await expectScreenPasses(m, `Um cartão por rolagem, depois de rolar ${where}`);
    await card.getByRole('button', { name: 'Mais ações para Pensantus' }).click();
    const only = m.getByRole('menuitem', { name: 'Aplicar só em Pensantus' });
    await expect(only).toBeVisible();
    await expectScreenPasses(m, `Um cartão por rolagem, o menu de um alvo ${where}`);
    await only.click();
    await expect(card.getByRole('button', { name: 'Aplicar nos outros 2' })).toBeVisible();
    await expectScreenPasses(m, `Um cartão por rolagem, um alvo feito ${where}`);
  } finally {
    await done();
  }
}
