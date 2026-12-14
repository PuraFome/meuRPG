import { expect } from '@playwright/test';
import { test } from './diagnostics';
import { layoutIssues } from './layout';

// What auditLayout (layout.ts) reports on fixed pages: one page per kind of finding, with its exact lines, and a clean page that
// reports none. The pages carry their own CSS (the font Liberation Sans, which Playwright's Linux dependencies install, and fixed
// pixel sizes), so a change in the checks shows as a change in these lines; without that font the measured lines differ.
// The pages have no web app behind them.

const css = `
  body { margin: 0; padding: 8px; font: 16px/22px 'Liberation Sans'; }
  .mat-icon { display: block; flex: none; width: 20px; height: 20px; overflow: hidden; font-size: 12px; line-height: 20px; }
  .btn { display: inline-flex; align-items: center; gap: 8px; height: 80px; padding: 0 12px; border: 1px solid #555; background: none; font: inherit; }
  mat-form-field { display: block; position: relative; height: 40px; border: 1px solid #555; }
  .mdc-floating-label--float-above { position: absolute; top: -8px; left: 0; }
`;

const html = (body: string) => `<style>${css}</style>${body}`;

test.beforeEach(async ({ page }) => {
  await page.setViewportSize({ width: 400, height: 300 });
});

test('um texto que corre sobre um ícone em mais de 2px é achado de overlap', async ({ page: p }) => {
  await p.setContent(
    html('<div aria-label="Busca" style="position: relative; height: 22px"><span class="mat-icon" style="position: absolute; left: 0; top: 1px">search</span>Buscar</div>'),
  );
  expect(await layoutIssues(p, 'Texto sobre o ícone')).toEqual([
    'Texto sobre o ícone: overlap <div> "Busca": "Buscar" runs 20px over the icon "search"',
  ]);
});

test('um item cortado na borda de uma caixa data-whole é achado de cut', async ({ page: p }) => {
  await p.setContent(
    html(
      '<div data-whole aria-label="Mãos" style="display: flex; width: 100px; overflow: hidden; white-space: nowrap"><span style="flex: none; width: 80px">um</span><span style="flex: none; width: 80px">duas mãos</span></div>',
    ),
  );
  expect(await layoutIssues(p, 'Item cortado')).toEqual([
    'Item cortado: cut <div> "Mãos": "duas mãos" spans 88px to 168px in a box from 8px to 108px: it is drawn cut',
  ]);
});

test('um ícone fora do meio das maiúsculas das palavras do botão é achado de icon-text', async ({ page: p }) => {
  await p.setContent(
    html('<button class="btn" aria-label="Salvar"><span class="mat-icon" style="position: relative; top: 6px">save</span>Salvar</button>'),
  );
  expect(await layoutIssues(p, 'Ícone deslocado')).toEqual([
    "Ícone deslocado: icon-text <button> \"Salvar\": the icon's middle is 7.0px below the middle of the capitals",
  ]);
});

test('o rótulo flutuante de um campo a menos de 4px das palavras acima é achado de label-touch', async ({ page: p }) => {
  await p.setContent(html('<div>Dados</div><mat-form-field><span class="mdc-floating-label--float-above">Dano a mais</span><input /></mat-form-field>'));
  expect(await layoutIssues(p, 'Rótulo colado')).toEqual([
    'Rótulo colado: label-touch <mat-form-field> "Dano a mais": the label "Dano a mais" is 3.0px under "Dados" (at least 4px)',
  ]);
});

test('uma página alinhada, com botão, cartão e campo com rótulo bem posto, não tem achados', async ({ page: p }) => {
  await p.setContent(
    html(`
      <div class="mr-panel" style="width: 300px; padding: 12px; border: 1px solid #555">
        <button class="btn" aria-label="Salvar"><span class="mat-icon">save</span>Salvar</button>
        <div style="margin-top: 16px">Dados</div>
        <div style="height: 16px"></div>
        <mat-form-field><span class="mdc-floating-label--float-above">Dano a mais</span><input /></mat-form-field>
      </div>`),
  );
  expect(await layoutIssues(p, 'Página alinhada')).toEqual([]);
});
