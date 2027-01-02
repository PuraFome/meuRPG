import { expect, type Browser, type Page } from '@playwright/test';

import { combatRPC, getEncounterRPC, passTurnsTo } from './combat-support';
import { beginCreatureCombat, tableForCreatureCombat, type CreatureCombatTable } from './creatures-combat-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { idOf, playRPC } from './offturn-damage-support';
import { newSignedInContext } from './support';

// Setup, through the API, for a damage of a player's creature that still waits on the player's own turn (#1767).

export interface WolfHit {
  m: Page;
  p: Page;
  campaignId: string;
  done: () => Promise<void>;
}

/**
 * Sálvia conjures two dire wolves. Goblin 1, last in the order, walks out of the first wolf's reach on its own turn; her
 * player takes the opportunity attack with the wolf, hits, and leaves the damage to roll. The master ends the goblin's turn,
 * so it is Sálvia's again.
 */
export async function wolfHitBeforeHerTurn(browser: Browser, name: string, player: { viewport?: { width: number; height: number }; colorScheme?: 'light' | 'dark' } = {}): Promise<WolfHit> {
  const wide = { width: 1280, height: 900 };
  const contexts = await Promise.all([
    newSignedInContext(browser, 'Mestre Teste', { viewport: wide }),
    newSignedInContext(browser, 'Jogador Teste', { viewport: player.viewport ?? wide, colorScheme: player.colorScheme }),
    newSignedInContext(browser, 'E-mail Não Verificado', { viewport: wide }),
  ]);
  const close = async () => {
    for (const c of contexts) {
      await c.close();
    }
  };
  let m: Page;
  let p: Page;
  let other: Page;
  let table: CreatureCombatTable;
  try {
    [m, p, other] = await Promise.all(contexts.map((c) => c.newPage()));
    await Promise.all([m, p, other].map((page) => page.goto('/')));
    table = await tableForCreatureCombat(m, p, other, `${name} ${Date.now()}`);
  } catch (err) {
    await close();
    throw err;
  }
  const { campaignId } = table;
  const done = async () => {
    await endOpenSessionRPC(m, campaignId);
    await close();
  };
  try {
    const enc = await beginCreatureCombat(m, table, { Sálvia: p, Toren: other }, { Sálvia: 20, Toren: 13, 'Capitão Goblin': 8, 'Goblin 2': 6, 'Goblin 1': 1 }, { 'Capitão Goblin': [21, 3], 'Goblin 1': [10, 8], 'Goblin 2': [20, 7] });
    const scope = { campaignId, encounterId: enc.id };
    await playRPC(p, 'CastSpell', {
      ...scope,
      casterId: idOf(enc, 'Sálvia'),
      spellKey: 'spell:conjure-animals',
      slot: { level: 3 },
      targets: [],
      d20Face: 8,
      summon: { option: 1, creatureKeys: ['monster:dire-wolf', 'monster:dire-wolf'] },
      idempotencyKey: crypto.randomUUID(),
    });
    await passTurnsTo(m, campaignId, 'Goblin 1');
    const wolfId = idOf(await getEncounterRPC(m, campaignId), 'Lobo atroz 1');
    const goblinId = idOf(enc, 'Goblin 1');
    // Its 2 x 2 squares touch the goblin, far from Sálvia and Toren, so the step away provokes the wolf alone.
    await combatRPC(m, 'MoveCombatant', { ...scope, combatantId: wolfId, col: 8, row: 7, forced: true });
    await combatRPC(m, 'MoveCombatant', { ...scope, combatantId: goblinId, col: 11, row: 8 });
    const offers = (await getEncounterRPC(p, campaignId)) as unknown as { opportunityOffers: { id: string; reactorId: string; attacks: { key: string }[] }[] };
    const offer = offers.opportunityOffers.find((o) => o.reactorId === wolfId)!;
    await playRPC(p, 'RollAttack', { ...scope, attackerId: wolfId, attackKey: offer.attacks[0].key, targetId: goblinId, opportunityOfferId: offer.id, d20Face: 19, idempotencyKey: crypto.randomUUID() });
    await combatRPC(m, 'EndTurn', { ...scope, expectedCombatantId: goblinId });
  } catch (err) {
    await done();
    throw err;
  }
  return { m, p, campaignId, done };
}

/** The player's page on Sálvia's turn, with the wolf's notice on it. */
export async function openOnHerTurn({ p, campaignId }: WolfHit): Promise<void> {
  await openSessionPage(p, campaignId);
  await expect(p.getByRole('heading', { name: 'Sua vez, Sálvia' })).toBeVisible();
  const notice = p.getByTestId('owed-damage').filter({ visible: true });
  await expect(notice).toContainText('Falta rolar o dano');
  await expect(notice).toContainText('Lobo atroz 1: Mordida em Goblin 1');
}

/** "Encerrar turno" before the wolf's damage is rolled: the refusal says which roll is owed. */
export async function refusedEnd(p: Page): Promise<void> {
  await p.getByRole('button', { name: 'Encerrar turno' }).click();
  // Her action is unused, so the button asks first.
  await p.locator('.ask__go').click();
  await expect(p.getByText('Falta rolar o dano: Lobo atroz 1, Mordida em Goblin 1.').filter({ visible: true })).toBeVisible();
}
