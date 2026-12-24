import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { combatRPC } from './combat-support';
import { openSessionPage } from './live-session-support';
import { pensantus } from './support';
import { secondPlayer } from './theatre-support';
import { beamCasterTable, beamRow, enterZoneRPC, expectOnMap, firstFootprint, openZoneMenu, zoneAction, zoneBadges, zoneCard, zoneOf, zoneTable, zonesPanel } from './zones-support';

// The areas that spells keep on the map (RN-37), on the two screens: the master's map and "Zonas ativas" panel, the player's
// (name, area and caster only, a hidden caster's zone not there at all: RN-10), the move picker, the question that ends a
// zone, and the saving throw the zone asks of a player's character. The table, the casts and the character's step into a
// zone come through the API; what is under test is what each screen reads.

const title = (page: Parameters<typeof zonesPanel>[0]) => zonesPanel(page).getByRole('heading', { level: 2 });

test(
  'o mestre vê as zonas no mapa e na lista com o teste, o dano e o tempo; o jogador lê só o nome, a área e quem conjurou',
  { tag: ['@RN-37', '@RN-10'] },
  async ({ browser }) => {
    test.setTimeout(300_000);
    const t = await zoneTable(browser, 'Zonas de magia');
    try {
      await openSessionPage(t.m, t.campaignId);
      await openSessionPage(t.p, t.campaignId);

      // The master: three zones, on the map ("Teia · Pensantus") and in the list with the numbers.
      await expect(title(t.m)).toHaveText('Zonas ativas (3)');
      for (const label of ['Raio Lunar · Druida', 'Raio Lunar · Sombra', 'Teia · Pensantus']) {
        await expectOnMap(t.m, label);
      }
      await expect(zoneBadges(t.m)).toHaveCount(3);
      const beam = zoneCard(t.m, 'Raio Lunar · Druida');
      await expect(beam).toContainText('Cilindro de 1,5 m de raio');
      await expect(beam).toContainText(/Constituição CD\s\d+/);
      await expect(beam).toContainText(/2d10 .*metade se passar/);
      await expect(beam).toContainText(/restam \d+ min/);
      await expect(beam).toContainText('Concentração de Druida');
      const web = zoneCard(t.m, 'Teia · Pensantus');
      await expect(web).toContainText('Cubo de 6 m');
      await expect(web).toContainText(/CD\s\d+/);
      await expect(web).toContainText('impedido; para se soltar');
      await expect(web).toContainText('Você decide');
      // The hidden caster's zone is the master's alone, and the card says so.
      await expect(zoneCard(t.m, 'Raio Lunar · Sombra')).toContainText('Só você vê');

      // The player: Teia (his own, with its numbers) has come, so the list already read everything cast before it.
      await expect(title(t.p)).toHaveText('Zonas ativas (2)');
      await expectOnMap(t.p, 'Teia · Pensantus');
      await expect(zoneCard(t.p, 'Teia · Pensantus')).toContainText(/CD\s\d+/);
      // Another caster's zone: the name, the area and the caster, with no save, damage, time or buttons (`details_hidden`).
      const bare = zoneCard(t.p, 'Raio Lunar · Druida');
      await expect(bare).toContainText('Cilindro de 1,5 m de raio');
      await expect(bare).not.toContainText(/Constituição|\bCD\b|2d10|radiante|restam|Concentração|Aqui/);
      await expect(bare.getByRole('button')).toHaveCount(0);
      await expect(zoneCard(t.p, 'Teia · Pensantus').getByRole('button')).toHaveCount(0);
      await expectOnMap(t.p, 'Raio Lunar · Druida');
      // The hidden caster's zone is absent from the list and from the map (two badges, two cards), and nothing names it.
      await expect(zonesPanel(t.p)).not.toContainText('Sombra');
      await expect(zoneBadges(t.p)).toHaveCount(2);
      await expect(zonesPanel(t.p)).not.toContainText('Só você vê');
    } finally {
      await t.done();
    }
  },
);

test(
  'o mestre move a zona que anda por ação e encerra outra depois de uma pergunta no lugar; as duas telas acompanham',
  { tag: ['@RN-37'] },
  async ({ browser }) => {
    test.setTimeout(300_000);
    const t = await zoneTable(browser, 'Mover e encerrar zona');
    try {
      await openSessionPage(t.m, t.campaignId);
      await openSessionPage(t.p, t.campaignId);
      await expect(title(t.m)).toHaveText('Zonas ativas (3)');
      await expect(title(t.p)).toHaveText('Zonas ativas (2)');

      // Raio Lunar moves by an action ("Mover"); Teia stays where it was put.
      // Teia has no "Mover" in its menu, only "Encerrar zona".
      const webMenu = await openZoneMenu(t.m, 'Teia · Pensantus');
      await expect(webMenu.getByRole('menuitem', { name: 'Encerrar zona', exact: true })).toBeVisible();
      await expect(webMenu.getByRole('menuitem', { name: 'Mover', exact: true })).toHaveCount(0);
      await t.m.keyboard.press('Escape');
      await expect(webMenu).toHaveCount(0);
      const masterBefore = await firstFootprint(t.m).getAttribute('d');
      const playerBefore = await firstFootprint(t.p).getAttribute('d');
      await zoneAction(t.m, 'Raio Lunar · Druida', 'Mover');

      // The move sheet: the map picks a square (the arrows start from the zone's own point), "Mover a zona" waits for one.
      const sheet = t.m.getByRole('dialog', { name: 'Mover o Raio Lunar' });
      await expect(sheet).toBeVisible();
      const move = sheet.getByRole('button', { name: 'Mover a zona' });
      await expect(move).toHaveAttribute('aria-disabled', 'true');
      const map = sheet.getByRole('group', { name: /Mapa de batalha/ });
      await map.focus();
      await map.press('ArrowRight');
      await map.press('ArrowRight');
      await expect(sheet.locator('.summary strong')).toBeVisible();
      await expect(move).not.toHaveAttribute('aria-disabled', 'true');
      await move.click();
      await expect(sheet).toHaveCount(0);

      // The footprint changed on the master's map and on the player's.
      await expect(firstFootprint(t.m)).not.toHaveAttribute('d', masterBefore ?? '');
      await expect(firstFootprint(t.p)).not.toHaveAttribute('d', playerBefore ?? '');
      await expect(title(t.m)).toHaveText('Zonas ativas (3)');

      // Teia ends after a question in place: "Não" leaves it, "Sim, encerrar" takes it off both screens.
      const web = zoneCard(t.m, 'Teia · Pensantus');
      await zoneAction(t.m, 'Teia · Pensantus', 'Encerrar zona');
      const ask = web.getByRole('group', { name: 'Encerrar a zona?' });
      await expect(ask).toContainText('Teia · Pensantus some do mapa e da lista de todo mundo.');
      await ask.getByRole('button', { name: 'Não' }).click();
      await expect(ask).toHaveCount(0);
      await expect(title(t.m)).toHaveText('Zonas ativas (3)');
      await zoneAction(t.m, 'Teia · Pensantus', 'Encerrar zona');
      await ask.getByRole('button', { name: 'Sim, encerrar' }).click();
      await expect(title(t.m)).toHaveText('Zonas ativas (2)');
      await expect(zoneCard(t.m, 'Teia · Pensantus')).toHaveCount(0);
      await expect(zoneBadges(t.m)).toHaveCount(2);
      await expect(title(t.p)).toHaveText('Zonas ativas (1)');
      await expect(zoneCard(t.p, 'Teia · Pensantus')).toHaveCount(0);
      await expect(zoneBadges(t.p)).toHaveCount(1);
      await expectOnMap(t.p, 'Raio Lunar · Druida');
    } finally {
      await t.done();
    }
  },
);

test(
  'o jogador que entra numa zona recebe o teste de resistência dela, com a habilidade e a metade do dano, sem a CD',
  { tag: ['@RN-37', '@RN-10'] },
  async ({ browser }) => {
    test.setTimeout(300_000);
    const t = await zoneTable(browser, 'Teste de uma zona');
    try {
      await openSessionPage(t.p, t.campaignId);
      await expect(title(t.p)).toHaveText('Zonas ativas (2)');
      // Pensantus is put on the point of Druida's Raio Lunar: the zone catches him as one who came in.
      await enterZoneRPC(t, await zoneOf(t.m, t.campaignId, 'spell:moonbeam', 'Druida'));

      const sheet = t.p.getByRole('dialog', { name: 'Raio Lunar de Druida' });
      await expect(sheet).toBeVisible();
      await expect(sheet).toContainText('Magia que ficou no mapa');
      await expect(sheet).toContainText('Você entrou na zona.');
      await expect(sheet).toContainText('Teste de resistência de Constituição');
      await expect(sheet).toContainText(/Se falhar: sofre dano radiante\. Se passar: metade do dano\./);
      // The DC is the caster's and the master's: the target's player reads no number and no gap where it would be.
      await expect(sheet).not.toContainText(/\bCD\b/);
      await expect(sheet.getByRole('button', { name: 'Deixar o mestre rolar por mim' })).toBeVisible();
    } finally {
      await t.done();
    }
  },
);

test(
  'o jogador que conjurou o Raio Lunar o move na própria vez pela linha da vez; quem fica na nova área faz o teste e outro jogador nunca tem a linha',
  { tag: ['@RN-37'] },
  async ({ browser }) => {
    test.setTimeout(300_000);
    let other: Awaited<ReturnType<typeof secondPlayer>> | null = null;
    const t = await beamCasterTable(browser, 'Mover o raio na vez', {
      join: async (master, campaignId) => {
        other = await secondPlayer(browser, master, campaignId, { ...pensantus, name: 'Bento' }, {}, { viewport: { width: 1280, height: 900 } });
      },
    });
    const bento = other!.page;
    try {
      // Bento stands two squares left of the beam, outside it.
      await combatRPC(t.m, 'MoveCombatant', { campaignId: t.campaignId, encounterId: t.encounterId, combatantId: t.id('Bento'), col: 10, row: 3 });
      await openSessionPage(bento, t.campaignId);

      await expect(zoneCard(t.p, 'Raio Lunar · Folha')).toContainText('No seu turno, mova com a ação, até 18 m.');
      await expect(zoneCard(bento, 'Raio Lunar · Folha')).toBeVisible();
      await expect(zoneCard(bento, 'Raio Lunar · Folha')).not.toContainText('No seu turno');
      await expect(beamRow(bento)).toHaveCount(0);

      const button = t.p.getByRole('button', { name: 'Mover o Raio Lunar' });
      await expect(beamRow(t.p)).toContainText('Até 18 m do ponto atual.');
      await button.click();
      const sheet = t.p.getByRole('dialog', { name: 'Mover o Raio Lunar' });
      await expect(sheet).toContainText('Gasta a ação de Folha.');
      const map = sheet.getByRole('group', { name: /Mapa de batalha/ });
      await map.focus();
      await map.press('ArrowLeft');
      await map.press('ArrowLeft');
      await sheet.getByRole('button', { name: 'Mover a zona' }).click();
      await expect(sheet).toHaveCount(0);
      await expect(button).toBeFocused();

      // The creature the beam now covers is asked for its save.
      const save = bento.getByRole('dialog', { name: 'Raio Lunar de Folha' });
      await expect(save).toContainText('Teste de resistência de Constituição');
      await save.getByRole('button', { name: 'Digitar o resultado' }).click();
      await save.getByLabel(/Resultado do d20/).fill('2');
      await save.getByRole('button', { name: 'Confirmar 2' }).click();
      await expect(save).toContainText('Falhou');

      // The action is spent: the row stays, off, with its reason.
      await expect(beamRow(t.p)).toContainText('Você já usou a sua ação neste turno.');
      await expect(beamRow(t.p).locator('button')).toHaveAttribute('aria-disabled', 'true');
      await expect(beamRow(bento)).toHaveCount(0);
    } finally {
      await other!.close();
      await t.done();
    }
  },
);
