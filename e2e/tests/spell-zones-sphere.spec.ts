import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { openSessionPage } from './live-session-support';
import { openActionTab } from './support';
import { beamListTable, beamRow, sphereTable, SPHERE_SPELL, tapWallSquare, zoneCard, zoneLayer, zoneOf } from './zones-support';

// Flaming Sphere on the map (RN-37): one free square for the sphere, the squares near it whose creatures save at the end of
// their turn, and the caster's bonus action, which rolls it into a creature. The other zones have specs of their own.

test('a Esfera Flamejante é conjurada num espaço livre: o ocupado é recusado com o nome de quem se vê, e a conjuração não atinge ninguém', { tag: ['@combat', '@RN-37'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await sphereTable(browser, 'Conjurar a esfera', { cast: false });
  const { m, p } = t;
  try {
    await openSessionPage(m, t.campaignId);
    await openSessionPage(p, t.campaignId);
    await openActionTab(p, 'Magias');
    await p.getByRole('button', { name: 'Conjurar Esfera Flamejante' }).click();
    const sheet = p.getByRole('dialog', { name: 'Conjurar Esfera Flamejante' });
    const map = sheet.getByRole('application', { name: /^Mapa: escolha/ });
    await expect(sheet).toContainText('Onde ela aparece');
    await expect(sheet).toContainText('Toque num espaço livre a até 18 m de você.');

    // Batedor's square is refused with the name; the square of the hidden one says nothing.
    await tapWallSquare(map, 13, 4);
    await expect(sheet.getByRole('alert')).toContainText('Batedor está nesse espaço. Escolha um espaço livre.');
    const next = sheet.getByRole('button', { name: 'Confirmar local' });
    await expect(next).toBeDisabled();
    await tapWallSquare(map, 16, 4);
    await expect(sheet.getByRole('alert')).toHaveCount(0);
    await expect(next).toBeEnabled();
    await expect(p.locator('body')).not.toContainText('Espreita');

    await tapWallSquare(map, 12, 3);
    await expect(next).toBeEnabled();
    await next.click();
    await expect(sheet).toContainText('Quem você vê perto dela');
    await expect(sheet.getByText('a 1,5 m da esfera')).toHaveCount(1); // Batedor alone, not Vigia
    await expect(sheet).toContainText('1 criatura perto dela');
    await expect(sheet.getByRole('note').filter({ hasText: 'A conjuração não atinge ninguém.' })).toContainText('Quem terminar o turno a até 1,5 m da esfera faz o teste.');
    await sheet.getByRole('button', { name: /^Conjurar/ }).click();
    await p.getByRole('dialog', { name: 'Esfera Flamejante conjurada' }).getByRole('button', { name: 'Voltar à sua vez' }).click();

    const zone = await zoneOf(m, t.campaignId, SPHERE_SPELL, 'Folha');
    expect(zone.squares).toHaveLength(1);
    for (const page of [m, p]) {
      await expect(zoneCard(page, 'Esfera Flamejante · Folha')).toContainText('Perto: Batedor');
      await expect(zoneLayer(page).locator('.zl__zone')).toHaveCount(1);
    }
    await expect(zoneCard(m, 'Esfera Flamejante · Folha')).toContainText('Você decide a luz: clara até 6 m dela, penumbra por mais 6 m.');
    await expect(zoneCard(p, 'Esfera Flamejante · Folha')).not.toContainText('Você decide');
  } finally {
    await t.done();
  }
});

test('quem conjurou a Esfera Flamejante a rola até uma criatura, que faz o teste na hora; nada diz ao jogador quem está escondido', { tag: ['@combat', '@RN-37'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await sphereTable(browser, 'Mover a esfera');
  const { m, p } = t;
  try {
    await openSessionPage(m, t.campaignId);
    await openSessionPage(p, t.campaignId);
    await expect(beamRow(p)).toContainText('Até 9 m. Se bater numa criatura, ela faz o teste e a esfera para.');
    await p.getByRole('button', { name: 'Mover a Esfera Flamejante' }).click();
    const sheet = p.getByRole('dialog', { name: 'Mover a Esfera Flamejante' });
    await expect(sheet).toContainText('Gasta a ação bônus de Folha.');
    const map = sheet.getByRole('group', { name: /Mapa de batalha/ });
    const status = sheet.getByRole('status').filter({ hasText: /esfera/ });

    // A free square first, then Vigia's: the sphere stops beside it.
    await map.focus();
    await map.press('ArrowRight');
    await expect(status).toContainText('1,5 m · 1 quadrado');
    await expect(status).toContainText('Quem terminar o turno a até 1,5 m da esfera faz o teste.');
    await expect(sheet.getByRole('button', { name: 'Mover a zona' })).toBeEnabled();
    for (const col of [14, 15, 16]) {
      await map.press('ArrowRight');
      await expect(status).toContainText(col === 16 ? 'A esfera bate em Vigia e para ao lado.' : `${(col - 12) * 1.5}`.replace('.', ','));
    }
    await expect(status).toContainText('Vigia faz o teste de Destreza agora.');
    await sheet.getByRole('button', { name: 'Mover e bater' }).click();
    await expect(sheet).toHaveCount(0);

    const zone = await zoneOf(m, t.campaignId, SPHERE_SPELL, 'Folha');
    expect(zone.origin).toEqual({ col: 15, row: 3 });
    await expect(beamRow(p)).toContainText('Ação bônus já usada');
    await expect(zoneCard(m, 'Esfera Flamejante · Folha')).toContainText('Perto: Vigia, Espreita');
    await expect(zoneCard(p, 'Esfera Flamejante · Folha')).toContainText('Perto: Vigia');
    await expect(p.locator('body')).not.toContainText('Espreita');
  } finally {
    await t.done();
  }
});

test('sem mapa, quem conjurou a Esfera Flamejante diz em quem ela bate, e só essa criatura faz o teste', { tag: ['@combat', '@RN-37'] }, async ({ browser }) => {
  test.setTimeout(180_000);
  const t = await beamListTable(browser, 'Mover a esfera sem mapa', { sphere: true });
  const { m, p } = t;
  try {
    await p.getByRole('button', { name: 'Mover a Esfera Flamejante' }).click();
    const sheet = p.getByRole('dialog', { name: 'Mover a Esfera Flamejante' });
    const status = sheet.getByRole('status');
    await expect(sheet).toContainText('A esfera bate em alguém? Escolha um.');
    await expect(sheet).toContainText('O mestre confere quem está perto da esfera.');
    await expect(sheet.getByRole('radio', { name: /^Em ninguém/ })).toBeChecked();
    await expect(status).toContainText('A esfera muda de lugar e não bate em ninguém.');
    await expect(sheet.getByRole('button', { name: 'Mover a esfera' })).toBeEnabled();

    await sheet.getByRole('radio', { name: /Vigia/ }).press('Space');
    await expect(status).toContainText('A esfera bate em Vigia e para ao lado.');
    await expect(status).toContainText('Vigia faz o teste de Destreza agora.');
    await expect(p.locator('body')).not.toContainText('Espreita');
    await sheet.getByRole('button', { name: 'Mover e bater' }).click();

    await expect(sheet).toHaveCount(0);
    await expect(beamRow(p)).toContainText('Ação bônus já usada');
    await expect(zoneCard(m, 'Esfera Flamejante · Folha')).toContainText('Perto: Vigia');
    await expect(zoneCard(p, 'Esfera Flamejante · Folha')).toContainText('Perto: Vigia');
    await expect(p.locator('body')).not.toContainText('Espreita');
  } finally {
    await t.done();
  }
});
