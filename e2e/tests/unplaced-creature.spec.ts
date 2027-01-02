import { expect } from '@playwright/test';

import { beginCreatureCombat, sessionRoute, tableForCreatureCombat } from './creatures-combat-support';
import { test } from './diagnostics';
import { endOpenSessionRPC } from './live-session-support';
import { waitForEncounterRevision } from './revision-support';
import { callRPC, newSignedInContext } from './support';

// A player's creature with no square (#1683): the app never places it, so it has a "Colocar" of its own beside its
// owner's, before the combat begins and during it. Pensantus and Nanquim come to the fight with no token on the map.

test('o familiar de quem não tem token tem o seu "Colocar", antes e durante o combate', { tag: ['@MR-037', '@RN-19'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const contexts = await Promise.all(
    (['Mestre Teste', 'Jogador Teste', 'E-mail Não Verificado'] as const).map((user) =>
      newSignedInContext(browser, user, { viewport: { width: 1280, height: 1000 } }),
    ),
  );
  const [m, p, t] = await Promise.all(contexts.map((c) => c.newPage()));
  await Promise.all([m.goto('/'), p.goto('/'), t.goto('/')]);
  const table = await tableForCreatureCombat(m, p, t, `O familiar sem quadrado ${Date.now()}`, { hero: 'pensantus', nanquim: true });
  const { campaignId, mapId } = table;
  try {
    for (const token of [{ characterId: table.heroId }, { creatureId: table.familiarId }]) {
      const res = await callRPC(m, 'meurpg.maps.v1.MapService/RemoveMapToken', { campaignId, mapId, ...token });
      expect(res.ok(), await res.text()).toBeTruthy();
    }
    const line = m.getByText('Nanquim está sem quadrado no mapa.');
    const raven = m.getByRole('button', { name: 'Colocar Nanquim perto do grupo' });
    const wizard = m.getByRole('button', { name: 'Colocar Pensantus perto do grupo' });
    const enc = await beginCreatureCombat(m, table, { Pensantus: p, Toren: t }, { Pensantus: 12, Toren: 20, Nanquim: 3 }, undefined, async () => {
      await m.goto(sessionRoute(campaignId));
      await expect(raven).toBeVisible();
      await expect(wizard).toBeVisible();
    });
    await expect(m.getByRole('button', { name: 'Próximo turno', exact: true })).toBeVisible();
    await waitForEncounterRevision([m], enc);
    await expect(line).toBeVisible();
    await expect(wizard).toBeVisible();
    await raven.click();
    await expect(line).toHaveCount(0);
    const id = enc.combatants.find((c) => c.label === 'Nanquim')!.id;
    await expect(m.locator(`.cm__tk[data-id="${id}"]`)).toBeVisible();
    await wizard.click();
    await expect(m.getByText(/sem quadrado no mapa/i)).toHaveCount(0);
  } finally {
    await endOpenSessionRPC(m, campaignId);
    await Promise.all(contexts.map((c) => c.close()));
  }
});
