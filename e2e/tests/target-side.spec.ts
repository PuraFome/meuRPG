import { expect, type Locator } from '@playwright/test';
import { test } from './diagnostics';

import { brisa, brisaSheet, passTurnsToAndWait } from './combat-support';
import { alliedTable } from './contests-support';
import { openSessionPage } from './live-session-support';
import { npcCardOf } from './master-warning-support';
import { openActionTab } from './support';

// The side of a target (docs/design/combat.md, "The side of a target"): who attacks decides it. What harms lists the other
// side first and the attacker's own side under its heading; what helps lists the own side first, with no heading. The
// master reads whose side it is. Brisa and Tavo are of the party, the two goblins are not.

const faces = { Brisa: 20, 'Goblin 1': 10, Tavo: 5, 'Goblin 2': 4 };

/** The names and the heading of a list, in the order drawn. */
const namesAndHeading = (list: Locator) => list.locator('app-side-mark.side, .target__name');

test('o ataque lista o outro lado primeiro, a cura lista o próprio lado primeiro, e o mestre lê de quem é o lado', { tag: ['@MR-012', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(240_000);
  const { m, p, campaignId, done } = await alliedTable(browser, 'Lados', brisa, brisaSheet, faces);
  try {
    await openSessionPage(p, campaignId);
    const asking = p.getByRole('region', { name: 'Escolha do alvo' });
    await openActionTab(p, 'Ataques');
    await p.getByRole('button', { name: 'Atacar com Maça' }).click();
    await asking.getByRole('button', { name: 'Escolher na lista' }).click();
    const attack = p.getByRole('radiogroup', { name: /^Escolha o alvo/ });
    await expect(namesAndHeading(attack)).toHaveText(['Goblin 1', 'Goblin 2', /Do seu lado$/, 'Tavo']);
    await p.getByRole('dialog').getByRole('button', { name: 'Fechar' }).first().click();
    await expect(p.getByRole('dialog')).toHaveCount(0);

    await openActionTab(p, 'Magias');
    await p.getByRole('button', { name: 'Conjurar Curar Ferimentos' }).click();
    await asking.getByRole('button', { name: 'Escolher na lista' }).click();
    const heal = p.getByRole('dialog').locator('app-cast-targets');
    await expect(namesAndHeading(heal)).toHaveText(['Brisa', 'Tavo', 'Goblin 1', 'Goblin 2']);

    // Goblin 1's turn: for it the party is the other side, and its own side is told by its name.
    await openSessionPage(m, campaignId);
    await passTurnsToAndWait(m, campaignId, 'Goblin 1', m);
    await npcCardOf(m, 'Goblin 1').getByRole('combobox', { name: 'Alvo' }).click();
    const aim = m.getByRole('listbox', { name: 'Alvo' });
    await expect(aim.getByRole('option')).toHaveText([/^\s*Brisa/, /^\s*Tavo/, /^\s*Goblin 2/]);
    await expect(aim.getByRole('group').locator('app-side-mark.side')).toHaveText(/Do lado do Goblin 1$/);
    await expect(aim.getByRole('group').getByRole('option')).toHaveText([/^\s*Goblin 2/]);
  } finally {
    await done();
  }
});
