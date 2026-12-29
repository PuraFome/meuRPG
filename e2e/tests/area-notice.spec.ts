import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { passTurnsToAndWait } from './combat-support';
import { openSessionPage } from './live-session-support';
import { castZoneRPC, moreZonesTable } from './zones-support';

// What an area did when the turn passed (#1977): the master reads it in the tab that is open, wherever the page is scrolled,
// the button that passes the turn stays in place, and "Entendi" leaves the tab open with the focus inside it.

for (const { width, height, tab } of [
  { width: 390, height: 844, tab: 'Mapa' },
  { width: 390, height: 844, tab: 'Ordem' },
  { width: 1280, height: 900, tab: 'Conversa' },
]) {
  test(
    `o aviso da área aparece com a aba ${tab} aberta a ${width} px, e "Entendi" mantém a aba com o foco nela`,
    { tag: ['@RN-37', '@a11y'] },
    async ({ browser }) => {
      test.setTimeout(240_000);
      const t = await moreZonesTable(browser, `Aviso da área ${tab}`, [
        { label: 'Druida', at: [3, 2], face: 20 },
        { label: 'Mago', at: [12, 3], face: 19 },
      ]);
      try {
        await castZoneRPC(t.m, t, t.id('Druida'), 'spell:grease', { col: 12, row: 3 }, 1);
        await t.m.setViewportSize({ width, height });
        await openSessionPage(t.m, t.campaignId);
        await passTurnsToAndWait(t.m, t.campaignId, 'Mago', [t.m]);
        const open = t.m.getByRole('tab', { name: new RegExp(`^${tab}`) });
        await open.click();
        await expect(open).toHaveAttribute('aria-selected', 'true');
        const next = t.m.getByRole('button', { name: 'Próximo turno' });
        const before = await next.boundingBox();

        await next.click();
        const notice = t.m.getByTestId('area-notice');
        await expect(notice).toHaveCount(1);
        await expect(notice).toContainText('Mago terminou o turno na Área Escorregadia');
        await expect(notice).toBeInViewport({ ratio: 1 });
        await expect(open).toHaveAttribute('aria-selected', 'true');
        expect(await next.boundingBox()).toEqual(before);

        await notice.getByRole('button', { name: 'Entendi' }).click();
        await expect(notice).toHaveCount(0);
        await expect(open).toHaveAttribute('aria-selected', 'true');
        await expect(t.m.getByRole('tabpanel', { name: new RegExp(`^${tab}`) }).locator(':focus')).toHaveCount(1);
      } finally {
        await t.done();
      }
    },
  );
}
