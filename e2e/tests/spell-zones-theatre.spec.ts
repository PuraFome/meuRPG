import { expect } from '@playwright/test';

import { test } from './diagnostics';
import { zoneCard, zoneListTable } from './zones-support';

// An area a spell keeps in a combat without a map (RN-37): the card says who is in it, the master says who comes in and who
// goes out, the app asks the saving throws, and a player reads nothing of a creature that is hidden.

const BEAM = 'Raio Lunar · Druida';

test('sem mapa, o mestre diz quem está na área, quem entra faz o teste e o jogador não lê quem está escondido', { tag: ['@combat', '@RN-37'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await zoneListTable(browser, 'Área sem mapa');
  const { m, p } = t;
  try {
    const card = zoneCard(m, BEAM);
    await expect(card).toContainText('Aqui: Batedor, Vigia');
    await expect(card).toContainText('Pega quem entra e quem começa o turno ali.');
    await expect(zoneCard(p, BEAM)).toContainText('Aqui: Batedor, Vigia');
    await expect(zoneCard(p, BEAM).getByRole('button')).toHaveCount(0);

    // The edit opens in place, on the first row, with nothing to save yet.
    await card.getByRole('button', { name: 'Quem está na área' }).click();
    const edit = card.getByRole('group', { name: 'Quem está na área do Raio Lunar?' });
    const live = edit.getByRole('status').locator('span'); // the sentence, without the icon's own name
    await expect(edit.getByRole('checkbox').first()).toBeFocused();
    await expect(edit.getByRole('checkbox')).toHaveCount(5);
    await expect(live).toHaveText('Nada mudou.');
    await expect(edit.getByRole('button', { name: 'Salvar' })).toBeDisabled();

    // The sentence says what saving does.
    await edit.getByRole('checkbox', { name: 'Batedor' }).press('Space');
    await expect(live).toHaveText('Batedor sai.');
    await edit.getByRole('checkbox', { name: 'Espreita' }).press('Space');
    await expect(live).toHaveText('Espreita entra: faz o teste agora. Batedor sai.');
    await edit.getByRole('button', { name: 'Salvar' }).click();

    // The master reads the hidden one, marked; the player reads who they see, and nothing of the other.
    await expect(edit).toHaveCount(0);
    await expect(card).toContainText('Aqui: Vigia, Espreita');
    await expect(card.getByRole('button', { name: 'Quem está na área' })).toBeFocused();
    await expect(zoneCard(p, BEAM)).toContainText('Aqui: Vigia');
    await expect(zoneCard(p, BEAM)).not.toContainText('Batedor');
    await expect(p.locator('body')).not.toContainText('Espreita');

    // The player's character comes in, and the player is asked the save.
    await card.getByRole('button', { name: 'Quem está na área' }).click();
    await edit.getByRole('checkbox', { name: 'Toren' }).press('Space');
    await expect(live).toHaveText('Toren entra: faz o teste agora.');
    await edit.getByRole('button', { name: 'Salvar' }).click();
    const save = p.getByRole('dialog', { name: 'Raio Lunar de Druida' });
    await expect(save).toBeVisible();
    await expect(save).toContainText('Você entrou na zona.');
    await expect(p.locator('body')).not.toContainText('Espreita');
  } finally {
    await t.done();
  }
});
