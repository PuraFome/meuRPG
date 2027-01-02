import { expect } from '@playwright/test';

import { attackCombatSquares, beginAttackCombatRPC, tableForCombat } from './combat-support';
import { test } from './diagnostics';
import { endOpenSessionRPC, openSessionPage } from './live-session-support';
import { newSignedInContext } from './support';

// With "reduce motion" on (the config's setting), a button that turns on has its new colour at once: never the grey of a button that
// is off while it already works, which a person sees and a contrast scan judges (#1538).

test('com menos movimento, o botão de rolar que volta a valer muda de cor no mesmo instante', { tag: ['@a11y', '@MR-014'] }, async ({ browser }) => {
  test.setTimeout(120_000);
  const master = await newSignedInContext(browser, 'Mestre Teste', { viewport: { width: 1280, height: 900 } });
  const player = await newSignedInContext(browser, 'Jogador Teste');
  const m = await master.newPage();
  const p = await player.newPage();
  await m.goto('/');
  await p.goto('/');
  const table = await tableForCombat(m, p, `Menos movimento ${Date.now()}`, true, true);
  const { campaignId } = table;
  try {
    await beginAttackCombatRPC(m, table, { 'Capitão Goblin': 20, Pensantus: 15, 'Goblin 1': 5, 'Goblin 2': 4 }, { ...attackCombatSquares, Pensantus: [5, 7], 'Capitão Goblin': [6, 7] });
    await openSessionPage(m, campaignId);
    // A mode the app did not suggest waits for its reason, and the roll with it.
    const card = m.getByRole('region', { name: /^(Ações do|Vez do) Capitão Goblin$/ });
    await card.getByRole('button', { name: /^Como rolar o d20/ }).click();
    await card.getByRole('radiogroup', { name: 'Como rolar o d20' }).getByText('Vantagem', { exact: true }).click();
    const roll = card.getByRole('button', { name: 'Rolar 2d20 no app' });
    await expect(roll).toHaveAttribute('aria-disabled', 'true');
    expect(await m.evaluate(() => matchMedia('(prefers-reduced-motion: reduce)').matches)).toBe(true);

    // Every state the button goes through until it is on: what it says it is and its label's colour, read in the very task that
    // changes it, before the browser draws a frame.
    const watch = await roll.evaluateHandle((button) => {
      const state = () => ({ on: button.getAttribute('aria-disabled') !== 'true', colour: getComputedStyle(button.querySelector('.mdc-button__label')!).color });
      const states = [state()];
      new MutationObserver(() => states.push(state())).observe(button, { attributes: true });
      return states;
    });
    await card.getByLabel('Motivo').fill('Terreno alto');
    await expect(roll).not.toHaveAttribute('aria-disabled', 'true');
    // The label at rest has the colour of the button that is on.
    const rest = await roll.evaluate((button) => getComputedStyle(button).color);
    await expect(roll.locator('.mdc-button__label')).toHaveCSS('color', rest);
    const states = await watch.jsonValue();
    expect(states[0].on).toBe(false);
    expect(states[0].colour).not.toBe(rest);
    expect(states.filter((s) => s.on).map((s) => s.colour)).toEqual(states.filter((s) => s.on).map(() => rest));
    expect(states.some((s) => s.on)).toBe(true);
  } finally {
    await endOpenSessionRPC(m, campaignId);
    await master.close();
    await player.close();
  }
});
