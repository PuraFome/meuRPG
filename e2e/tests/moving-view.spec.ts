import { expect } from '@playwright/test';

import { setGridRPC } from './combat-support';
import { test } from './diagnostics';
import { getMapRPC } from './editor-support';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { tableForScenes } from './scene-support';
import { callRPC, newSignedInContext, pensantus } from './support';

const NAME = 'Elowen';
const COLUMNS = 24;

// MR-012: outside a fight, a player on a phone moves with the map on screen, in a view inside the session's page, and nothing that
// waits for them is hidden by it.
test(
  'no celular o jogador anda três passos com o mapa à vista, e o teste que o mestre pede no meio aparece sobre a vista',
  { tag: ['@MR-012', '@RN-10'] },
  async ({ browser }) => {
    test.setTimeout(240_000);
    const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
    const player = await newSignedInContext(browser, 'Jogador Teste', { viewport: { width: 390, height: 844 } });
    const m = await master.newPage();
    const p = await player.newPage();
    let campaignId = '';
    try {
      await Promise.all([m.goto('/'), p.goto('/')]);
      const table = await tableForScenes(m, p, `Mover com o mapa ${Date.now()}`, false, {}, { ...pensantus, name: NAME });
      campaignId = table.campaignId;
      await setGridRPC(m, campaignId, table.mapId, COLUMNS);
      const res = await callRPC(m, 'meurpg.maps.v1.MapService/SetMapPlayersMove', { campaignId, mapId: table.mapId, enabled: true });
      expect(res.ok(), await res.text()).toBeTruthy();
      const column = async () => {
        const { tokens } = await getMapRPC(m, campaignId, table.mapId);
        const token = tokens.find((t) => t.characterId === table.characterId && !t.creatureId) as { xBp: number };
        return Math.floor((token.xBp * COLUMNS) / 10000);
      };
      const from = await column();
      await openSessionPage(m, campaignId);
      await openSessionPage(p, campaignId);

      await p.getByRole('button', { name: `Mover ${NAME}`, exact: true }).click();
      await expect(p.getByRole('heading', { level: 1, name: `Mover ${NAME}` })).toBeFocused();
      const right = p.getByRole('button', { name: 'Um quadrado para a direita' });
      const go = p.getByRole('button', { name: `Mover ${NAME}`, exact: true });
      const step = async (n: number) => {
        await right.click();
        await go.click();
        await expect.poll(column).toBe(from + n);
        await expect(p.getByRole('status').filter({ hasText: `${NAME} andou 1` })).toBeVisible();
      };
      // The map, the box and the button are on screen together: nothing scrolls.
      await expect(p.getByRole('group', { name: /^Mapa/ }).first()).toBeInViewport();
      await expect(go).toBeInViewport();
      await step(1);
      await step(2);

      // The master asks for a check: its sheet opens over the view, and the card stays above it once the sheet is put away.
      await m.getByRole('button', { name: 'Pedir teste em grupo' }).click();
      const ask = m.getByTestId('group-ask');
      await ask.getByLabel('Teste', { exact: true }).selectOption({ label: 'Furtividade' });
      await ask.getByLabel(/^CD \(/).fill('13');
      await ask.getByRole('button', { name: 'Pedir o teste' }).click();
      const sheet = p.getByRole('dialog');
      await expect(sheet.getByText('O mestre pede um teste de Furtividade.')).toBeVisible();
      await p.keyboard.press('Escape');
      await expect(sheet).toHaveCount(0);
      await expect(p.getByRole('button', { name: 'Rolar o teste' })).toBeVisible();
      await expect(p.getByRole('heading', { level: 1, name: `Mover ${NAME}` })).toBeVisible();
      await step(3);

      // A look at the sheet and back: the map is where it was, with the token in sight.
      const token = p.locator('app-moving-view app-map-token').first();
      const place = await token.boundingBox();
      const tabs = p.getByRole('navigation', { name: 'Seções da sessão' });
      await tabs.getByRole('button', { name: 'Ficha' }).click();
      await expect(token).toBeHidden();
      await tabs.getByRole('button', { name: 'Cena' }).click();
      await expect(token).toBeInViewport();
      expect(await token.boundingBox()).toEqual(place);

      await p.getByRole('button', { name: 'Voltar à sessão' }).click();
      await expect(p.getByRole('button', { name: `Mover ${NAME}`, exact: true })).toBeFocused();
    } finally {
      await endOpenSessionRPC(m, campaignId);
      await master.close();
      await player.close();
    }
  },
);
