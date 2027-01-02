import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  GetMoveOptionsResponseSchema,
  ReachableSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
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

class Observer {
  constructor(private readonly seen: () => void) {}
  observe(): void {
    this.seen();
  }
  disconnect(): void {
    return;
  }
}

async function page(columns: number, rows: number, fog = true) {
  const states = Array.from({ length: rows }, (_, r) =>
    Array.from({ length: columns }, (_, c) => (c <= 5 && r <= 3 ? 'B' : '.')).join(''),
  );
  const fixture = TestBed.createComponent(MovePage);
  const ref = fixture.componentRef;
  ref.setInput('encounter', encounter({ gridColumns: columns, gridRows: rows, combatants: [me] }));
  ref.setInput('image', { url: 'map.png', width: columns * 60, height: rows * 60 });
  ref.setInput('mapName', 'Cripta');
  ref.setInput('options', options);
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
  return { fixture, el, map, press, off, said, chosen };
}

describe('MovePage counts from its window', () => {
  beforeEach(() => {
    room = { width: 390, height: 400 };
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

  it('reads a square before the grid as any square the server did not list', async () => {
    const t = await page(12, 8);
    const status = async (col: number, row: number) => {
      t.fixture.componentRef.setInput('start', { col, row });
      await t.fixture.whenStable();
      expect(t.chosen()).toEqual({ col, row });
      return [t.el.querySelector('app-move-status')!.textContent, t.said().go];
    };
    const inside = await status(1, 1);
    expect(await status(-2, 3)).toEqual(inside);
    expect(inside[1]).toBe(true);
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
