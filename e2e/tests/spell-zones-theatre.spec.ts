import { expect } from '@playwright/test';

import { test } from './diagnostics';
import { beamListTable, beamRow, zoneCard, zoneListTable } from './zones-support';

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

test('sem mapa, quem conjurou move o Raio Lunar pela lista de quem vê, gasta a ação e nada diz quem está escondido', { tag: ['@combat', '@RN-37'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await beamListTable(browser, 'Mover sem mapa');
  const { m, p } = t;
  try {
    const row = p.getByRole('button', { name: 'Mover o Raio Lunar' });
    await expect(beamRow(p)).toContainText('Até 18 m do ponto atual.');
    await row.click();
    const sheet = p.getByRole('dialog', { name: 'Mover o Raio Lunar' });
    await expect(sheet).toContainText('Quem fica na nova área? Marque todos.');
    await expect(sheet).toContainText('O mestre confere quem está na área.');
    await expect(sheet.getByRole('application')).toHaveCount(0); // no map to pick on

    // Who is inside now is marked; the hidden one is in no row and in no count.
    const batedor = sheet.getByRole('checkbox', { name: /Batedor/ });
    await expect(sheet.getByRole('checkbox')).toHaveCount(3);
    await expect(batedor).toBeChecked();
    await expect(sheet.getByRole('status')).toContainText('1 criatura na nova área.');
    await batedor.press('Space');
    await expect(sheet.getByRole('status')).toContainText('Ninguém na nova área.');
    await sheet.getByRole('checkbox', { name: /Vigia/ }).press('Space');
    await expect(sheet.getByRole('status')).toContainText('1 criatura na nova área.');
    await expect(p.locator('body')).not.toContainText('Espreita');
    await sheet.getByRole('button', { name: 'Mover o raio' }).click();

    await expect(sheet).toHaveCount(0);
    await expect(beamRow(p)).toContainText('Você já usou a sua ação neste turno.');
    await expect(zoneCard(p, 'Raio Lunar · Folha')).toContainText('Aqui: Vigia');
    await expect(zoneCard(m, 'Raio Lunar · Folha')).toContainText('Aqui: Vigia');
    await expect(p.locator('body')).not.toContainText('Espreita');
  } finally {
    await t.done();
  }
});
