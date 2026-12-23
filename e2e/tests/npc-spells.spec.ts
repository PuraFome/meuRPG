import { expect } from '@playwright/test';

import { pickChoice } from './casting-support';
import { passTurnsToAndWait } from './combat-support';
import { test } from './diagnostics';
import { openSessionPage } from './live-session-support';
import { holdFight, openNpcCard } from './npc-spells-support';

// An NPC casts from its card (MR-014, RN-22): what it does to a player's character, read on that player's screen.

test(
  'um NPC conjura Imobilizar Pessoa num personagem, e o jogador é chamado a fazer o teste de resistência',
  { tag: ['@MR-014', '@RN-22'] },
  async ({ browser }) => {
    test.setTimeout(240_000);
    const t = await holdFight(browser, 'Imobilizar Pessoa do NPC');
    const { m, p, campaignId } = t;
    try {
      await openSessionPage(p, campaignId);
      const card = await openNpcCard(m, campaignId, 'Fanático');
      await card.getByRole('tab', { name: /^Magias/ }).click();
      await card.getByRole('button', { name: '2º nível, 3 livres de 3, 2 magias', exact: true }).click();
      await card.getByRole('button', { name: /^Conjurar Imobilizar Pessoa/ }).click();
      const cast = m.getByRole('dialog');
      await pickChoice(cast, 'Pensantus');
      await cast.getByRole('button', { name: 'Conjurar Imobilizar Pessoa' }).click();
      await expect(cast.getByRole('heading', { name: 'Imobilizar Pessoa conjurada' })).toBeVisible();
      await expect(cast.getByText('Fanático está concentrado em Imobilizar Pessoa.')).toBeVisible();
      await cast.getByRole('button', { name: 'Fechar', exact: true }).last().click();
      await expect(cast).toHaveCount(0);

      await passTurnsToAndWait(m, campaignId, 'Pensantus', [m, p]);
      await expect(p.getByTestId('effect-note')).toContainText(/Você está Paralisad[oa]\./);
      await expect(p.getByRole('group', { name: 'Imobilizar Pessoa' })).toContainText('De Fanático');

      // Ending the paralysed turn asks the player for the save.
      await p.getByRole('button', { name: 'Encerrar turno' }).click();
      const save = p.getByRole('dialog', { name: 'Teste de resistência do fim do turno' });
      await expect(save.getByRole('heading', { name: 'Fim do seu turno' })).toBeFocused();
      await expect(save).toContainText('Teste de resistência de Sabedoria.');
      for (const name of ['Rolar no app', 'Digitar o resultado', 'Deixar o mestre rolar por mim']) {
        await expect(save.getByRole('button', { name })).toBeVisible();
      }
    } finally {
      await t.done();
    }
  },
);
