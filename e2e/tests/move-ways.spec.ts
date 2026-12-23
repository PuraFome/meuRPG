import { expect } from '@playwright/test';
import { test } from './diagnostics';

import { masterLog } from './combat-layout';
import { getEncounterRPC, passTurnsTo } from './combat-support';
import { toren as torenBuild, torenSheet } from './combat-support';
import { sessionRoute } from './creatures-combat-support';
import { openSessionPage } from './live-session-support';
import { movingTable, pickRadio, tapSquare } from './move-support';
import { flyingTable, grappleRPC, halflingPath, nanquim, proneRPC, tapNanquim } from './move-ways-support';

// "A pé" or "Voando", prone and a jump that drags on a map (#1229, #1164, #1161). The creature with both speeds is the raven of
// move-ways-support.ts. Toren is the prone creature that only walks, and the one that grapples.

test('quem anda e voa escolhe na página Mover, pousa no próprio quadrado, e o mestre escolhe no cabeçalho do mapa', { tag: ['@MR-034', '@MR-037'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await flyingTable(browser, 'A pé ou voando');
  const { m, p, campaignId } = t;
  try {
    await p.goto(sessionRoute(campaignId));
    await m.goto(sessionRoute(campaignId));
    // The master's head: the choice with the creature's name, with "Alcance" off.
    const head = m.getByRole('radiogroup', { name: 'Nanquim: a pé ou voando' });
    await expect(head).toBeVisible();
    await expect(head.getByRole('radio', { name: 'Voando · 15,0 m' })).toBeChecked();
    await expect(m.getByRole('checkbox', { name: /^Alcance d/ })).not.toBeChecked();

    await p.getByRole('button', { name: 'Mover o Nanquim' }).click();
    await expect(p.getByRole('heading', { name: 'Mover Nanquim' })).toBeVisible();
    const ways = p.getByRole('radiogroup', { name: 'A pé ou voando' });
    await expect(ways.getByRole('radio', { name: 'Voando · 15,0 m' })).toBeChecked();
    await expect(ways.getByRole('radio', { name: 'A pé · 3,0 m' })).not.toBeChecked();
    // No jump in the air, and the own square is refused while flying.
    await expect(p.getByRole('radiogroup', { name: 'Como se mover' })).toHaveCount(0);
    await tapNanquim(p, campaignId);
    await expect(p.getByRole('alert').filter({ hasText: 'Você já está aqui' })).toBeVisible();
    // Choosing alone changes nothing on the server.
    await pickRadio(ways, 'A pé');
    await expect(p.getByRole('radiogroup', { name: 'Como se mover' })).toBeVisible();
    expect((await nanquim(p, campaignId)).airborne).toBe(true);
    await tapNanquim(p, campaignId);
    const card = p.getByRole('status').filter({ hasText: 'Mover 0,0 m' });
    await expect(card).toContainText('A pé. Depois restam 3,0 m.');
    await expect(p.locator('label', { hasText: 'A pé' })).toBeInViewport({ ratio: 1 });
    await p.getByRole('button', { name: 'Mover para cá' }).click();
    await expect(p.getByRole('heading', { name: 'Mover Nanquim' })).toHaveCount(0);
    const landed = await nanquim(p, campaignId);
    expect(landed.airborne ?? false).toBe(false);
    expect(landed.movementUsedDft ?? 0).toBe(0);
    // The page opens on where the creature is now.
    await p.getByRole('button', { name: 'Mover o Nanquim' }).click();
    await expect(ways.getByRole('radio', { name: 'A pé · 3,0 m' })).toBeChecked();

    // Prone on the ground: "Voando" and "Saltar" are off with one reason.
    await proneRPC(m, campaignId, 'Nanquim');
    const flying = ways.getByRole('radio', { name: /^Voando/ });
    await expect(flying).toBeDisabled();
    await expect(flying).toHaveAccessibleDescription('Levante-se antes de saltar ou voar.');
    await expect(p.getByRole('radio', { name: 'Saltar' })).toBeDisabled();
    await expect(p.getByText('Levante-se antes de saltar ou voar.')).toBeInViewport({ ratio: 1 });
    // The master's choice is never held back.
    await expect(head.getByRole('radio', { name: /^Voando/ })).toBeEnabled();
  } finally {
    await t.done();
  }
});

test('derrubado que só anda: Saltar desligado com o motivo, sem escolha de voo', { tag: ['@MR-034'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await flyingTable(browser, 'Derrubado no mapa');
  const { m, campaignId } = t;
  const toren = t.t;
  try {
    await passTurnsTo(m, campaignId, 'Toren');
    await proneRPC(m, campaignId, 'Toren');
    await toren.goto(sessionRoute(campaignId));
    await toren.getByRole('button', { name: 'Mover', exact: true }).first().click();
    await expect(toren.getByRole('heading', { name: 'Mover Toren' })).toBeVisible();
    await expect(toren.getByRole('radiogroup', { name: 'A pé ou voando' })).toHaveCount(0);
    const jump = toren.getByRole('radio', { name: 'Saltar' });
    await expect(jump).toBeDisabled();
    await expect(jump).toHaveAccessibleDescription('Levante-se antes de saltar.');
  } finally {
    await t.done();
  }
});

test('o salto à distância arrasta a criatura agarrada: a frase, onde ela para e o registro do salto', { tag: ['@MR-034'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  const t = await movingTable(browser, 'Salto arrastando', { Toren: 20, 'Goblin 1': 15, 'Capitão Goblin': 10, 'Goblin 2': 4 }, {
    at: { 'Goblin 1': [6, 7] },
    character: { build: torenBuild, sheet: torenSheet },
  });
  const { m, p, campaignId } = t;
  try {
    await grappleRPC(p, m, campaignId, 'Toren', 'Goblin 1');
    await openSessionPage(p, campaignId);
    await p.getByRole('button', { name: 'Mover', exact: true }).click();
    await pickRadio(p, 'Saltar');
    await tapSquare(p, 4, 7);
    await expect(p.getByTestId('drag-text')).toHaveText(/^Você salta 1 casa para o oeste; o Goblin 1, que você agarra, vem atrás e para ao lado de onde você cai, na casa marcada\.$/);
    await p.getByRole('button', { name: /^Saltar para cá/ }).click();
    await expect(p.getByRole('heading', { name: 'Saltar Toren' })).toHaveCount(0);
    const after = (await getEncounterRPC(m, campaignId)).combatants;
    const at = (label: string) => after.find((c) => c.label === label) as unknown as { col?: number; row?: number };
    expect([at('Toren').col, at('Toren').row]).toEqual([4, 7]);
    // The Goblin came along, to the square beside the landing.
    expect([at('Goblin 1').col, at('Goblin 1').row]).toEqual([5, 7]);
    await openSessionPage(m, campaignId);
    await expect(await masterLog(m)).toContainText(/Toren saltou 1,5\sm, gasta 3,0\sm de movimento \(arrastando\)/);
  } finally {
    await t.done();
  }
});

test('um halfling vê o caminho pelo espaço de uma criatura maior, e não pelo de uma do seu tamanho', { tag: ['@MR-034'] }, async ({ browser }) => {
  test.setTimeout(300_000);
  await halflingPath(browser, 'Halfling entre criaturas', {});
});
