import { TestBed } from '@angular/core/testing';

import type { Square } from '../../core/combat/combat-grid';
import { combatant, spellZone } from '../../core/combat/combat-testing';
import type { Vision } from '../../core/maps/vision';
import { centred, squareSide, stubScreen } from '../../../test-phone';
import { ZoneMoveMap } from './zone-move-map';

const zone = spellZone({
  id: 'z1',
  sizeFt: 5,
  origin: { col: 20, row: 14 },
  squares: [{ col: 20, row: 14 }],
});
const goblin = combatant({ id: 'g1', label: 'Goblin 1', col: 23, row: 14 });
const unseen = combatant({ id: 'g2', label: 'Goblin 2', col: 25, row: 14, hidden: true });

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

async function setup(
  over: {
    phone?: boolean;
    coarse?: boolean;
    columns?: number;
    rows?: number;
    master?: boolean;
    fog?: Vision;
    combatants?: ReturnType<typeof combatant>[];
    /** Where the area stands. */
    origin?: Square;
  } = {},
) {
  stubScreen(over.phone ?? true, over.coarse ?? over.phone ?? true);
  const columns = over.columns ?? 60;
  const rows = over.rows ?? 40;
  const fixture = TestBed.createComponent(ZoneMoveMap);
  const ref = fixture.componentRef;
  ref.setInput('image', { url: 'map.png', width: 1200, height: 800 });
  ref.setInput('columns', columns);
  ref.setInput('rows', rows);
  ref.setInput('combatants', over.combatants ?? [goblin, unseen]);
  const origin = over.origin;
  ref.setInput(
    'zone',
    origin ? spellZone({ id: 'z1', sizeFt: 5, origin, squares: [origin] }) : zone,
  );
  ref.setInput('rangeFt', 60);
  ref.setInput('master', over.master ?? false);
  ref.setInput('fog', over.fog ?? null);
  const picks: Square[] = [];
  fixture.componentInstance.pick.subscribe((p) => {
    picks.push(p);
    ref.setInput('picked', p);
  });
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const pick = async (col: number, row: number) => {
    ref.setInput('picked', { col, row });
    await fixture.whenStable();
  };
  const press = async (name: string) => {
    el.querySelector<HTMLButtonElement>(`[aria-label="${name}"]`)!.click();
    await fixture.whenStable();
  };
  const scroller = () => el.querySelector<HTMLElement>('.scroller')!;
  const diamonds = () =>
    [...el.querySelectorAll<HTMLElement>('.ao__diamond')].map((d) => parseFloat(d.style.left));
  const live = () => plain(el.querySelector('p[role="status"]')?.textContent);
  return { fixture, el, picks, pick, press, scroller, diamonds, columns, live };
}

describe('ZoneMoveMap on a phone', () => {
  it('opens with squares of 44 px, centred on where the area stands, with the zoom under the map', async () => {
    const t = await setup();
    expect(squareSide(t.el, 60)).toBe(44);
    expect([t.scroller().scrollLeft, t.scroller().scrollTop]).toEqual(centred(20, 14, 44));
    const zoom = t.el.querySelector('[aria-label="Afastar o mapa"]')!;
    expect(zoom.closest('.below')!.querySelector('.mr-legend')).not.toBeNull();
    expect(t.el.querySelector('.nudge')).toBeNull();
  });

  it('says the two gestures above the map', async () => {
    const t = await setup();
    const hint = t.el.querySelector('.hint')!;
    expect(hint.classList).not.toContain('mr-visually-hidden');
    expect(plain(hint.firstChild?.textContent)).toBe(
      'Toque para escolher o ponto; arraste para mover o mapa.',
    );
    expect(hint.querySelector('.mr-visually-hidden')!.textContent).toContain('As setas');
  });

  it('says nothing of dragging where the whole map already fits', async () => {
    const t = await setup({ columns: 8, rows: 6 });
    expect(plain(t.el.querySelector('.hint')!.firstChild?.textContent)).toBe(
      'Toque para escolher o ponto.',
    );
  });

  it('brings a square the arrows or the nudge moved out of the window back into it', async () => {
    const t = await setup();
    await t.pick(20, 14);
    const group = t.el.querySelector('[role="group"][tabindex="0"]')!;
    t.scroller().scrollLeft = 0;
    group.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
    await t.fixture.whenStable();
    expect(t.scroller().scrollLeft).toBeGreaterThan(0);
    await t.press('Afastar o mapa');
    t.scroller().scrollLeft = 0;
    await t.press('Um quadrado para a direita');
    expect(t.scroller().scrollLeft).toBeGreaterThan(0);
  });

  it('takes a tap on a token as its square', async () => {
    const t = await setup();
    t.el.querySelector('[data-id="g1"]')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await t.fixture.whenStable();
    expect(t.picks).toHaveLength(1);
  });

  it('puts the diamond in the corner of a square with a creature, and not under one unseen', async () => {
    const t = await setup();
    await t.pick(23, 14);
    // the area's own diamond, then the picked square's
    expect(t.diamonds()[1]).toBeCloseTo((23.9 / 60) * 100, 3);
    await t.pick(25, 14);
    expect(t.diamonds()[1]).toBeCloseTo((25.5 / 60) * 100, 3);
    const master = await setup({ master: true });
    await master.pick(25, 14);
    expect(master.diamonds()[1]).toBeCloseTo((25.9 / 60) * 100, 3);
  });

  it('draws a square with a hidden creature as an empty one to a player', async () => {
    const draw = async (combatants: ReturnType<typeof combatant>[]) => {
      const t = await setup({ combatants });
      await t.pick(25, 14);
      const html = t.el.querySelector('app-combat-map')!.innerHTML;
      TestBed.resetTestingModule();
      return html.replace(/zone-move-map-\d+/g, 'id');
    };
    expect(await draw([goblin, unseen])).toBe(await draw([goblin]));
  });

  it('puts the diamond of where the area stands in the corner when a creature is there', async () => {
    const t = await setup({ combatants: [{ ...goblin, col: 20 }] });
    expect(t.diamonds()[0]).toBeCloseTo((20.9 / 60) * 100, 3);
  });

  it('runs the line from side to side of the two squares', async () => {
    const t = await setup();
    await t.pick(24, 14);
    const line = t.el.querySelector('.cm__path line')!;
    expect(Number(line.getAttribute('x1'))).toBeCloseTo((21 / 60) * 100, 3);
    expect(Number(line.getAttribute('x2'))).toBeCloseTo((24 / 60) * 100, 3);
  });

  it('offers "Ajustar o ponto" under 44 px, and moves the point a square', async () => {
    const t = await setup();
    await t.pick(24, 14);
    expect(t.el.querySelector('.nudge')).toBeNull();
    await t.press('Afastar o mapa');
    await t.press('Um quadrado para a direita');
    expect(t.picks.at(-1)).toEqual({ col: 25, row: 14 });
  });

  it('counts the name of a square from the window', async () => {
    // the same 8 x 6 squares seen, with the area in them
    const names = async (columns: number, rows: number, at: Square, master = false) => {
      const states = new Uint8Array(columns * rows);
      for (let row = at.row; row < at.row + 6; row++) {
        states.fill(3, row * columns + at.col, row * columns + at.col + 8);
      }
      const fog = { columns, rows, fogEnabled: true, states, tiles: [] } as unknown as Vision;
      const origin = { col: at.col + 1, row: at.row + 1 };
      const t = await setup({ columns, rows, fog, master, origin, combatants: [] });
      await t.press('Afastar o mapa');
      await t.pick(origin.col, origin.row);
      const said: string[] = [];
      for (const way of ['direita', 'esquerda', 'esquerda', 'esquerda', 'esquerda']) {
        await t.press(`Um quadrado para a ${way}`);
        said.push(t.live());
      }
      TestBed.resetTestingModule();
      return said;
    };
    const corner = await names(8, 6, { col: 0, row: 0 });
    expect(await names(40, 30, { col: 17, row: 12 })).toEqual(corner);
    expect(corner[0]).toMatch(/^Coluna 5, linha 4, /);
    expect(corner[4]).toMatch(/^Coluna 1, linha 4, /);
    // the master's count is the grid's
    expect((await names(40, 30, { col: 17, row: 12 }, true))[0]).toMatch(/^Coluna 20, linha 14, /);
  });

  it('steps past the edge only for a player on a map with fog', async () => {
    const states = new Uint8Array(2400).fill(1);
    const fog = { columns: 60, rows: 40, fogEnabled: true, states, tiles: [] } as unknown as Vision;
    const edge = async (over: Parameters<typeof setup>[0]) => {
      const t = await setup({ columns: 60, rows: 40, ...over });
      await t.press('Afastar o mapa');
      await t.pick(59, 14);
      await t.press('Um quadrado para a direita');
      TestBed.resetTestingModule();
      return t.picks.at(-1);
    };
    expect(await edge({ fog })).toEqual({ col: 60, row: 14 });
    expect(await edge({ fog, master: true })).toEqual({ col: 59, row: 14 });
  });
});

describe('ZoneMoveMap with a mouse', () => {
  it('shows the whole map, with no zoom, no nudge and the line from centre to centre', async () => {
    const t = await setup({ phone: false });
    await t.pick(24, 14);
    expect(squareSide(t.el, 60)).toBeNull();
    expect(t.el.querySelector('[aria-label="Afastar o mapa"]')).toBeNull();
    expect(t.el.querySelector('.nudge')).toBeNull();
    const line = t.el.querySelector('.cm__path line')!;
    expect(Number(line.getAttribute('x1'))).toBeCloseTo((20.5 / 60) * 100, 3);
    expect(t.diamonds()[1]).toBeCloseTo((24.5 / 60) * 100, 3);
  });

  it('says nothing of dragging to a finger on a wide screen, where the map is whole', async () => {
    const t = await setup({ phone: false, coarse: true });
    expect(plain(t.el.querySelector('.hint')!.firstChild?.textContent)).toBe(
      'Toque para escolher o ponto.',
    );
  });

  it('takes a click on a token too', async () => {
    const t = await setup({ phone: false });
    t.el.querySelector('[data-id="g1"]')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await t.fixture.whenStable();
    expect(t.picks).toHaveLength(1);
  });
});
