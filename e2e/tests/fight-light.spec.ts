import { expect } from '@playwright/test';
import { combatRPC, getEncounterRPC } from './combat-support';
import { test } from './diagnostics';
import { beginFogCombat, sessionRoute } from './fog-support';
import { HEARD, SEEN, atLightTable, openListeningSceneRPC, setBaseLightRPC } from './light-support';
import { openActionTab, viaTargetList } from './support';

// The light counts for both sides (MR-036): dim light gives a Perception check disadvantage unless it is by hearing or smell, and an
// attacker the target does not see has advantage.

test('na penumbra o teste de Percepção pede dois d20, e o "pela audição" um só @MR-036', async ({ browser }) => {
  await atLightTable(browser, {}, 'Penumbra', async ({ table, mp, bp }) => {
    await setBaseLightRPC(mp, table, 'LIGHT_LEVEL_DIM');
    await openListeningSceneRPC(mp, table);
    await bp.goto(sessionRoute(table.campaignId));

    await bp.getByRole('button', { name: `Rolar ${SEEN}` }).click();
    const seen = bp.getByRole('dialog', { name: `Rolar ${SEEN}` });
    // The sheet learns of the light when the server refuses one die alone: nothing is rolled or spent.
    await seen.getByRole('button', { name: 'Digitar o resultado' }).click();
    await seen.getByLabel(/Role 1d20 para/).fill('17');
    await seen.getByRole('button', { name: /^Confirmar/ }).click();
    await expect(seen.getByText('Esta rolagem leva 2 d20')).toBeVisible();
    await seen.getByLabel('Primeiro d20').fill('17');
    await seen.getByLabel('Segundo d20').fill('4');
    await seen.getByRole('button', { name: /^Confirmar/ }).click();
    await expect(seen.getByText('Você está na penumbra: desvantagem na Percepção')).toBeVisible();
    await seen.getByRole('button', { name: 'Voltar à cena' }).click();

    await bp.getByRole('button', { name: `Rolar ${HEARD}` }).click();
    const heard = bp.getByRole('dialog', { name: `Rolar ${HEARD}` });
    await heard.getByRole('button', { name: 'Digitar o resultado' }).click();
    await heard.getByLabel(/Role 1d20 para/).fill('17');
    await heard.getByRole('button', { name: /^Confirmar/ }).click();
    await expect(heard.getByRole('button', { name: 'Voltar à cena' })).toBeVisible();
    await expect(heard.getByText('penumbra')).toHaveCount(0);
  });
});

test('quem ataca sem ser visto rola com vantagem, e a folha diz @MR-036', async ({ browser }) => {
  await atLightTable(browser, {}, 'Sem ser visto', async ({ table, mp, ap }) => {
    await beginFogCombat(mp, table);
    // The minion has no darkvision: in the dark it does not see the gnome, who sees it (18 m).
    const encounter = await getEncounterRPC(mp, table.campaignId);
    const goblin = encounter.combatants.find((c) => c.label === 'Goblin 1')!;
    await combatRPC(mp, 'MoveCombatant', { campaignId: table.campaignId, encounterId: encounter.id, combatantId: goblin.id, col: 6, row: 8 });
    await ap.goto(sessionRoute(table.campaignId));
    const actions = await openActionTab(ap, 'Ataques');
    await actions.getByRole('button', { name: 'Atacar com Golpe desarmado' }).click();
    const sheet = ap.getByRole('dialog');
    await viaTargetList(ap, sheet);
    await sheet.getByRole('radiogroup').getByText('Goblin 1', { exact: true }).click();
    const mode = sheet.getByRole('radiogroup', { name: 'Como rolar o d20' });
    await expect(mode.getByRole('radio', { name: /Vantagem/ }).first()).toBeChecked();
    await expect(sheet.getByText(/não vê|Outra fonte/).first()).toBeVisible();
    await expect(sheet.getByText('névoa')).toHaveCount(0);
  });
});
