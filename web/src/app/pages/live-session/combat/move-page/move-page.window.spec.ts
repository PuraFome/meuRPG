import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  GetMoveOptionsResponseSchema,
  MoveRefusal,
  ReachableSquareSchema,
  RefusedSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { JumpLimitsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { decodeVision } from '../../../../core/maps/vision';
import { visionResponse } from '../../../../core/maps/vision-testing';
import { MovePage } from './move-page';

// The same part is known on every map: columns 0 to 5 of rows 0 to 3. With two squares around it
// the window begins at -2 and is 10 by 8.
const me = combatant({
  id: 'p',
  label: 'Pensantus',
  mine: true,
  col: 2,
  row: 2,
  movementLeftDft: 300,
});
const options = create(GetMoveOptionsResponseSchema, {
  movementLeftDft: 300,
  reachable: [create(ReachableSquareSchema, { col: 3, row: 2, costDft: 50, leftAfterDft: 250 })],
});

/** The size the map's scroller has; jsdom lays nothing out. */
let room: { width: number; height: number };
let measures: (() => void)[] = [];

class Observer {
  constructor(private readonly seen: () => void) {}
  observe(): void {
    measures.push(this.seen);
    this.seen();
  }
  disconnect(): void {
    return;
  }
}

/** The walls of the known part: its last column and its last row, and the squares behind them that a map has. */
const walled = (columns: number, rows: number) => {
  const refused = [];
  for (let row = 0; row < Math.min(rows, 6); row++) {
    for (let col = 0; col < Math.min(columns, 8); col++) {
      if (col >= 5 || row >= 3) {
        refused.push(create(RefusedSquareSchema, { col, row, reason: MoveRefusal.WALL }));
      }
    }
  }
  return create(GetMoveOptionsResponseSchema, { ...options, refused });
};

async function page(columns: number, rows: number, fog = true, given = options, who = me) {
  const states = Array.from({ length: rows }, (_, r) =>
    Array.from({ length: columns }, (_, c) => (c <= 5 && r <= 3 ? 'B' : '.')).join(''),
  );
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  ref.setInput('encounter', encounter({ gridColumns: columns, gridRows: rows, combatants: [who] }));
  ref.setInput('image', { url: 'map.png', width: columns * 60, height: rows * 60 });
  ref.setInput('mapName', 'Cripta');
  ref.setInput('options', given);
  ref.setInput(
    'jumps',
    create(JumpLimitsSchema, { longRunningDft: 300, longStandingDft: 300, runningStart: true }),
  );
  if (fog) {
    ref.setInput('fog', decodeVision(visionResponse(states)));
  }
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const map = () => el.querySelector<HTMLElement>('.cm')!;
  const button = (name: string) => el.querySelector<HTMLButtonElement>(`[aria-label="${name}"]`)!;
  const press = async (name: string, times = 1) => {
    for (let n = 0; n < times; n++) {
      button(name).click();
      await fixture.whenStable();
    }
  };
  const off = (name: string) => button(name).getAttribute('aria-disabled') === 'true';
  const said = () => ({
    frame: [map().style.getPropertyValue('--cols'), map().style.getPropertyValue('--rows')],
    width: map().style.width,
    zoom: [off('Afastar o mapa'), off('Aproximar o mapa')],
    go: el.querySelector('.move__go')!.classList.contains('move__go--off'),
    words: el.querySelector('.move')!.textContent,
  });
  const chosen = () => fixture.componentInstance['chosen']();
  const tap = async (col: number, row: number) => {
    ref.setInput('start', { col, row });
    await fixture.whenStable();
    return said();
  };
  const jumpMode = async () => {
    // The second radio of "Andar · Saltar".
    el.querySelectorAll<HTMLInputElement>('input[type="radio"]')[1].click();
    await fixture.whenStable();
  };
  const status = () => el.querySelector('app-move-status')!.textContent!;
  return { fixture, el, map, press, off, said, chosen, tap, jumpMode, status };
}

describe('MovePage counts from its window', () => {
  beforeEach(() => {
    room = { width: 390, height: 400 };
    measures = [];
    vi.stubGlobal('ResizeObserver', Observer);
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: false,
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
    for (const [name, of] of [
      ['offsetWidth', () => room.width],
      ['offsetHeight', () => room.height],
    ] as const) {
      Object.defineProperty(HTMLElement.prototype, name, { configurable: true, get: of });
    }
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(HTMLElement.prototype, 'offsetWidth');
    Reflect.deleteProperty(HTMLElement.prototype, 'offsetHeight');
  });

  it('lets the arrows go to the first and last square of a window that begins at -2', async () => {
    const t = await page(12, 8);
    await t.press('Um quadrado para a esquerda', 12);
    await t.press('Um quadrado para cima', 12);
    expect(t.chosen()).toEqual({ col: -2, row: -2 });
    await t.press('Um quadrado para a direita', 14);
    await t.press('Um quadrado para baixo', 12);
    expect(t.chosen()).toEqual({ col: 7, row: 5 });
  });

  it('says a square off the grid has no way to it, walking and jumping', async () => {
    const t = await page(12, 8);
    // One step and three steps from the mover, and far.
    for (const [col, row] of [
      [-1, 2],
      [-2, 3],
      [-2, -2],
    ]) {
      expect((await t.tap(col, row)).go).toBe(true);
      expect(t.status()).toContain('Sem caminho reto');
      expect(t.status()).not.toContain('Longe demais');
    }
    await t.jumpMode();
    for (const [col, row] of [
      [-1, 2],
      [-2, -2],
    ]) {
      expect((await t.tap(col, row)).go).toBe(true);
      expect(t.status()).toContain('Sem caminho');
      expect(t.status()).toContain('Um salto não atravessa parede.');
    }
  });

  it('says a large creature whose space passes the edge has no way to it, walking and jumping', async () => {
    const t = await page(6, 4, true, options, { ...me, spaceSquares: 2 });
    // The corner is on the grid; the space is not.
    for (const jumping of [false, true]) {
      if (jumping) {
        await t.jumpMode();
      }
      for (const [col, row] of [
        [5, 2],
        [3, 3],
      ]) {
        expect((await t.tap(col, row)).go).toBe(true);
        expect(t.status()).toContain('Sem caminho');
        expect(t.status()).not.toContain('Longe demais');
      }
    }
  });

  it('says and does the same on two maps whose known part ends at walls, tap by tap', async () => {
    // The known part, its walls, the squares behind them and the squares before the grid.
    const taps = [
      [3, 2],
      [1, 1],
      [5, 2],
      [2, 3],
      [6, 2],
      [2, 4],
      [7, 5],
      [-1, 2],
      [-2, -2],
    ];
    const walk = async (columns: number, rows: number) => {
      const t = await page(columns, rows, true, walled(columns, rows));
      const seen = [t.said()];
      for (const jumping of [false, true]) {
        if (jumping) {
          await t.jumpMode();
        }
        for (const [col, row] of taps) {
          seen.push(await t.tap(col, row));
        }
        await t.press('Aproximar o mapa');
        seen.push(t.said());
        await t.press('Afastar o mapa');
        seen.push(t.said());
      }
      TestBed.resetTestingModule();
      return seen;
    };
    expect(await walk(6, 4)).toEqual(await walk(12, 8));
  });

  it('keeps a chosen size of square when the room changes, and steps from the size shown', async () => {
    const t = await page(12, 8);
    const resize = async (width: number, height: number) => {
      room = { width, height };
      measures.forEach((seen) => seen());
      await t.fixture.whenStable();
    };
    // Whole is 31 px: the first step is 40 px.
    await resize(310, 400);
    await t.press('Aproximar o mapa');
    expect(t.map().style.width).toBe('400px');
    // Whole is 29 px now: the map stays.
    await resize(290, 400);
    expect(t.map().style.width).toBe('400px');
    await t.press('Aproximar o mapa');
    expect(t.map().style.width).toBe('520px');
    // Whole is 45 px: "-" from 52 px goes back to it.
    await resize(450, 400);
    await t.press('Afastar o mapa');
    expect(t.said()).toMatchObject({ width: '450px', zoom: [true, false] });
  });

  it('keeps the chosen square in view when the room shrinks under a zoomed map', async () => {
    for (const [name, of] of [
      ['clientWidth', () => room.width],
      ['clientHeight', () => room.height],
    ] as const) {
      Object.defineProperty(HTMLElement.prototype, name, { configurable: true, get: of });
    }
    try {
      const t = await page(12, 8);
      await t.press('Aproximar o mapa', 2);
      await t.tap(3, 5);
      const scroller = t.el.querySelector<HTMLElement>('.move__scroll')!;
      const before = scroller.scrollTop;
      room = { width: 390, height: 200 };
      measures.forEach((seen) => seen());
      await t.fixture.whenStable();
      // The square is 7 of the window's rows down, 52 px each, with a square and a half under it.
      expect(scroller.scrollTop).toBeGreaterThan(before);
      expect(scroller.scrollTop).toBe(8 * 52 + 1.5 * 52 - 200);
    } finally {
      Reflect.deleteProperty(HTMLElement.prototype, 'clientWidth');
      Reflect.deleteProperty(HTMLElement.prototype, 'clientHeight');
    }
  });

  it('says and does the same on two maps of different size with the same part known', async () => {
    const walk = async (columns: number, rows: number) => {
      const t = await page(columns, rows);
      const seen = [t.said()];
      for (const [name, times] of [
        ['Um quadrado para a esquerda', 12],
        ['Um quadrado para cima', 12],
        ['Aproximar o mapa', 1],
        ['Aproximar o mapa', 1],
        ['Aproximar o mapa', 1],
        ['Afastar o mapa', 2],
      ] as const) {
        await t.press(name, times);
        seen.push(t.said());
      }
      const ratio = t.el.querySelector<HTMLElement>('.move__map')!.style;
      const out = { seen, ratio: ratio.getPropertyValue('--move-ratio') };
      TestBed.resetTestingModule();
      return out;
    };
    const small = await walk(8, 6);
    expect(small).toEqual(await walk(20, 12));
    expect(small.seen[0].frame).toEqual(['10', '8']);
    expect(small.ratio).toBe('1.25');
  });

  it('opens whole in the room it has, then goes through the larger sizes', async () => {
    const t = await page(12, 8);
    // 10 by 8 squares in 390 by 400: 39 px.
    expect(t.said()).toMatchObject({ width: '390px', zoom: [true, false] });
    await t.press('Aproximar o mapa');
    expect(t.map().style.width).toBe('400px');
    await t.press('Aproximar o mapa');
    expect(t.said()).toMatchObject({ width: '520px', zoom: [false, true] });
    await t.press('Afastar o mapa', 2);
    expect(t.map().style.width).toBe('390px');
  });

  it('never shows a chosen size below the whole, and "−" never enlarges', async () => {
    room = { width: 200, height: 160 };
    const t = await page(12, 8);
    await t.press('Aproximar o mapa');
    expect(t.said()).toMatchObject({ width: '300px', zoom: [false, false] });
    const measure = async (width: number, height: number) => {
      room = { width, height };
      measures.forEach((seen) => seen());
      await t.fixture.whenStable();
    };
    await measure(390, 400);
    expect(t.said()).toMatchObject({ width: '390px', zoom: [true, false] });
    await t.press('Afastar o mapa');
    await measure(200, 160);
    // The chosen size is kept.
    expect(t.said()).toMatchObject({ width: '300px', zoom: [false, false] });
    await measure(390, 400);
    await t.press('Aproximar o mapa');
    expect(t.map().style.width).toBe('400px');
  });

  it('opens a large map with no fog whole, on half pixels', async () => {
    room = { width: 396, height: 400 };
    const t = await page(24, 16, false);
    expect(t.said()).toMatchObject({ frame: ['24', '16'], width: '396px', zoom: [true, false] });
    await t.press('Aproximar o mapa');
    expect(t.map().style.width).toBe('720px');
  });

  it('has no zoom to do when the whole map is 52 px a square or more', async () => {
    room = { width: 600, height: 480 };
    const t = await page(12, 8);
    expect(t.said()).toMatchObject({ width: '600px', zoom: [true, true] });
  });
});
