import { expect, type Locator, type Page } from '@playwright/test';
import { test } from './diagnostics';
import { setGridRPC } from './combat-support';
import { layersOf } from './editor-support';
import { reloadAndStay } from './leave-support';
import { clickStartCombat, endOpenSessionRPC, openSessionPage, startSessionRPC } from './live-session-support';
import { canvasPng, createMapRPC, createPointRPC, setCurrentMapRPC, tableForMaps, uploadImageRPC } from './maps-support';
import { createCapitaoRPC } from './stage-support';
import { callRPC, newSignedInContext } from './support';

// "Sair sem salvar?" (#1641) and "Mudar a grade?" on the grid page (#1639): what was typed, or painted, is not thrown
// away without a question.

const question = (page: Page): Locator => page.getByRole('dialog', { name: 'Sair sem salvar?' });

/** A campaign with its master (and a player who joined), a map with one battle point, and the map's address. */
async function withMap(master: Page, player: Page, name: string) {
  await master.goto('/');
  const table = await tableForMaps(master, player, `${name} ${Date.now()}`);
  const image = await uploadImageRPC(master, table.campaignId, 'Mapa', await canvasPng(master, 1200, 800, 'Mapa'));
  const mapId = await createMapRPC(master, table.campaignId, 'Vale Seco', image);
  return { table, mapId, campaign: `/campaigns/${table.campaignId}`, map: `/campaigns/${table.campaignId}/maps/${mapId}` };
}

test('sair de um ponto do mapa com texto não salvo pergunta, no link, no voltar do navegador e ao recarregar', { tag: '@MR-008' }, async ({ browser }) => {
  const masterContext = await newSignedInContext(browser, 'Mestre Teste');
  const playerContext = await newSignedInContext(browser, 'Jogador Teste');
  try {
    const master = await masterContext.newPage();
    const s = await withMap(master, await playerContext.newPage(), 'Sair do ponto');
    await createPointRPC(master, s.table.campaignId, s.mapId, { kind: 'BATTLE', name: 'Fosso escondido', xBp: 4000, yBp: 6000 });
    const onMap = new RegExp(`/maps/${s.mapId}$`);
    const onCampaign = new RegExp(`${s.campaign}$`);

    // From the campaign to the map inside the app, so the browser's "back" has somewhere to go.
    await master.goto(s.campaign);
    await master.getByRole('link', { name: /^Vale Seco/ }).click();
    await master.getByRole('button', { name: /^Fosso escondido, Batalha/ }).click();
    const name = master.getByRole('textbox', { name: 'Nome', exact: true });
    await name.fill('Fosso escondido na trilha');

    const ask = question(master);
    await master.getByRole('link', { name: 'Voltar para a campanha' }).click();
    await expect(ask).toContainText('O que você escreveu em Fosso escondido ainda não foi salvo.');
    await expect(ask).toContainText('Se sair agora, ele se perde.');
    await ask.getByRole('button', { name: 'Continuar editando' }).click();
    await expect(ask).toBeHidden();
    await expect(master.getByRole('link', { name: 'Voltar para a campanha' })).toBeFocused();
    await expect(master).toHaveURL(onMap);

    await master.getByRole('link', { name: 'Montar o encontro deste ponto' }).click();
    await ask.getByRole('button', { name: 'Continuar editando' }).click();
    await expect(master).toHaveURL(onMap);

    // The browser's back: refused, the address stays; Esc is "Continuar editando".
    await master.goBack();
    await expect(ask).toBeVisible();
    await master.keyboard.press('Escape');
    await expect(ask).toBeHidden();
    await expect(master).toHaveURL(onMap);
    await expect(name).toHaveValue('Fosso escondido na trilha');

    await reloadAndStay(master);
    await expect(name).toHaveValue('Fosso escondido na trilha');

    // The history is as it was: "back" still leads to the campaign, and "forward" back to the map.
    await master.goBack();
    await ask.getByRole('button', { name: 'Sair e descartar' }).click();
    await expect(master).toHaveURL(onCampaign);
    await master.goForward();
    await expect(master).toHaveURL(onMap);

    // An untouched point, and one typed back, ask nothing.
    await master.getByRole('button', { name: /^Fosso escondido, Batalha/ }).click();
    await name.fill('Outro nome');
    await name.fill('Fosso escondido');
    await master.getByRole('link', { name: 'Voltar para a campanha' }).click();
    await expect(master).toHaveURL(onCampaign);
  } finally {
    await masterContext.close();
    await playerContext.close();
  }
});

test('as notas do mestre, o NPC pela metade e a ficha nova pela metade perguntam antes de sair', { tag: ['@MR-004', '@MR-005'] }, async ({ browser }) => {
  const masterContext = await newSignedInContext(browser, 'Mestre Teste');
  const playerContext = await newSignedInContext(browser, 'Jogador Teste');
  try {
    const master = await masterContext.newPage();
    await master.goto('/');
    const table = await tableForMaps(master, await playerContext.newPage(), `Sair da ficha ${Date.now()}`);
    const captain = await createCapitaoRPC(master, table.campaignId);
    const campaign = `/campaigns/${table.campaignId}`;
    const ask = question(master);

    // The notes.
    await master.goto(`${campaign}/characters/${captain}`);
    const notes = master.getByRole('textbox', { name: 'Notas' });
    await notes.fill('Foge quando o bando cai.');
    await master.getByRole('link', { name: 'Voltar para a campanha' }).click();
    await expect(ask).toContainText('O que você escreveu nas notas ainda não foi salvo.');
    await ask.getByRole('button', { name: 'Continuar editando' }).click();
    await expect(notes).toHaveValue('Foge quando o bando cai.');
    await master.getByRole('button', { name: 'Salvar notas' }).click();
    await expect(master.getByText('Notas salvas.')).toBeVisible();
    await master.getByRole('link', { name: 'Voltar para a campanha' }).click();
    await expect(master).toHaveURL(new RegExp(`${campaign}$`));

    // The short NPC form: the app's name and "Cancelar".
    await master.goto(`${campaign}/npcs/new/minion`);
    await master.getByLabel('Nome do personagem').fill('Goblin da ponte');
    await master.getByRole('link', { name: 'MeuRPG', exact: true }).click();
    await expect(ask).toContainText('O que você escreveu neste NPC ainda não foi salvo.');
    await ask.getByRole('button', { name: 'Continuar editando' }).click();
    await reloadAndStay(master);
    await master.getByRole('link', { name: 'Cancelar', exact: true }).click();
    await ask.getByRole('button', { name: 'Sair e descartar' }).click();
    await expect(master).toHaveURL(new RegExp(`${campaign}$`));

    // A new sheet, half filled.
    await master.goto(`${campaign}/reserved/new`);
    await master.getByLabel('Nome do personagem', { exact: true }).fill('Ícaro');
    await master.getByRole('link', { name: 'Cancelar', exact: true }).click();
    await expect(ask).toContainText('O que você escreveu nesta ficha ainda não foi salvo.');
    await ask.getByRole('button', { name: 'Sair e descartar' }).click();
    await expect(master).toHaveURL(new RegExp(`${campaign}$`));
  } finally {
    await masterContext.close();
    await playerContext.close();
  }
});

test('"Mudar a grade", pelo link de "Iniciar combate", pergunta antes de apagar o que foi pintado', { tag: ['@MR-013', '@RN-25'] }, async ({ browser }) => {
  const masterContext = await newSignedInContext(browser, 'Mestre Teste');
  const playerContext = await newSignedInContext(browser, 'Jogador Teste');
  let campaignId = '';
  const master = await masterContext.newPage();
  try {
    const s = await withMap(master, await playerContext.newPage(), 'Grade no combate');
    campaignId = s.table.campaignId;
    await setGridRPC(master, campaignId, s.mapId, 20);
    const painted = await callRPC(master, 'meurpg.maps.v1.MapService/PaintMapCells', {
      campaignId,
      mapId: s.mapId,
      layer: 'MAP_LAYER_WALL',
      value: 1,
      squares: [{ col: 2, row: 2 }, { col: 3, row: 2 }],
    });
    expect(painted.ok(), await painted.text()).toBeTruthy();
    await setCurrentMapRPC(master, campaignId, s.mapId);
    await startSessionRPC(master, campaignId);
    await openSessionPage(master, campaignId);
    await clickStartCombat(master);
    await master.getByRole('dialog', { name: 'Iniciar combate' }).getByRole('link', { name: 'Mudar a grade' }).click();

    const columns = master.getByLabel('Quadrados de 1,5 m na largura');
    await columns.fill('21');
    await master.getByRole('button', { name: 'Salvar grade' }).click();
    await expect(master.getByRole('heading', { name: 'Mudar a grade?' })).toBeFocused();
    await expect(master.getByText('Mudar a grade apaga o terreno, as paredes, a cobertura, a luz e as portas pintados, e o que os jogadores já viram.')).toBeVisible();
    await master.getByRole('button', { name: 'Voltar', exact: true }).click();
    await expect(columns).toHaveValue('21');
    expect((await layersOf(master, campaignId, s.mapId)).wall).toBe(2);

    await master.getByRole('button', { name: 'Salvar grade' }).click();
    await master.getByRole('button', { name: 'Apagar e mudar a grade' }).click();
    await expect(master).toHaveURL(/\/session$/);
    expect((await layersOf(master, campaignId, s.mapId)).wall).toBe(0);
  } finally {
    await endOpenSessionRPC(master, campaignId);
    await masterContext.close();
    await playerContext.close();
  }
});
