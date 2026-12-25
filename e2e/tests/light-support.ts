import { expect, type Browser, type Page } from '@playwright/test';
import { tableForFog, type FogOptions, type FogTable } from './fog-support';
import { endOpenSessionRPC } from './live-session-support';
import { addActionRPC, openSceneRPC } from './scene-support';
import { createPointRPC } from './maps-support';
import { callRPC, newSignedInContext } from './support';

// The light in a fight and in a Perception check (MR-036): the cave of the fog specs, with a scene on it whose two Perception
// actions differ only by "Pela audição ou pelo olfato".

export const SEEN = 'Olhar a guarita';
export const HEARD = 'Escutar atrás da porta';

export interface LightScene {
  table: FogTable;
  mp: Page;
  ap: Page;
  bp: Page;
}

/** The master's, Pensantus's player's and Toren's pages at a table of the cave; the session ends whatever `body` does. */
export async function atLightTable(browser: Browser, options: FogOptions, name: string, body: (scene: LightScene) => Promise<void>, context: Parameters<typeof newSignedInContext>[2] = {}): Promise<void> {
  const master = await newSignedInContext(browser, 'Mestre Teste', context);
  const pensantus = await newSignedInContext(browser, 'Jogador Teste', context);
  const toren = await newSignedInContext(browser, 'E-mail Não Verificado', context);
  const [mp, ap, bp] = await Promise.all([master.newPage(), pensantus.newPage(), toren.newPage()]);
  let campaignId = '';
  try {
    const table = await tableForFog(mp, ap, bp, `${name} ${Date.now()}`, options);
    campaignId = table.campaignId;
    await body({ table, mp, ap, bp });
  } finally {
    if (campaignId) {
      await endOpenSessionRPC(mp, campaignId);
    }
    await Promise.all([master.close(), pensantus.close(), toren.close()]);
  }
}

/** The fog's base light over the whole cave. */
export async function setBaseLightRPC(master: Page, table: FogTable, baseLight: 'LIGHT_LEVEL_DIM' | 'LIGHT_LEVEL_DARK'): Promise<void> {
  const res = await callRPC(master, 'meurpg.maps.v1.MapService/SetMapFog', { campaignId: table.campaignId, mapId: table.mapId, fogEnabled: true, baseLight });
  expect(res.ok(), await res.text()).toBeTruthy();
}

/** A scene open on the cave with the two Perception actions; returns its point. */
export async function openListeningSceneRPC(master: Page, table: FogTable): Promise<string> {
  const pointId = await createPointRPC(master, table.campaignId, table.mapId, { kind: 'SCENE', name: 'A porta da guarita', xBp: 3000, yBp: 6000, revealed: true });
  await addActionRPC(master, table, pointId, { key: 'skill:perception', name: SEEN });
  const res = await callRPC(master, 'meurpg.maps.v1.MapService/AddSceneAction', {
    campaignId: table.campaignId,
    mapId: table.mapId,
    pointId,
    key: 'skill:perception',
    name: HEARD,
    notBySight: true,
  });
  expect(res.ok(), await res.text()).toBeTruthy();
  await openSceneRPC(master, table.campaignId, pointId);
  return pointId;
}
