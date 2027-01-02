import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  type GetMoveOptionsResponse,
  GetMoveOptionsResponseSchema,
  MoveRefusal,
  ReachableSquareSchema,
  RefusedSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { JumpLimitsSchema } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { lineLengthDft } from '../../../../core/combat/jump-plan';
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

/** The known part ends at walls: columns from 5 and rows from 3 are behind them, on whatever of the map goes that far. */
const behind = (col: number, row: number) => col >= 5 || row >= 3;

/** The squares of the grid within `dft` of the mover, as the server walks them (`Judged`, `JumpOptions`). */
const within = (columns: number, rows: number, dft: number) =>
  Array.from({ length: columns * rows }, (_, i) => ({
    col: i % columns,
    row: Math.floor(i / columns),
  })).filter((at) => (at.col !== me.col || at.row !== me.row) && lineLengthDft(me, at) <= dft);

const reached = (columns: number, rows: number, dft: number) =>
  within(columns, rows, dft)
    .filter(({ col, row }) => !behind(col, row))
    .map((at) => create(ReachableSquareSchema, { ...at, costDft: lineLengthDft(me, at) }));

/** A walk's answer: every square of its circle, reached or refused with the reason. */
const walkAnswer = (left: number) => (columns: number, rows: number) =>
  create(GetMoveOptionsResponseSchema, {
    movementLeftDft: left,
    reachable: reached(columns, rows, left),
    refused: within(columns, rows, left)
      .filter(({ col, row }) => behind(col, row))
      .map((at) => create(RefusedSquareSchema, { ...at, reason: MoveRefusal.WALL })),
  });

/** The same walk with an enemy on the third row before the wall: every square of that row past it is refused for the
 * enemy, the ones behind the wall too. */
const enemyAnswer = (columns: number, rows: number) => {
  const past = (at: { col: number; row: number }) => at.row === me.row && at.col > 3;
  const walk = walkAnswer(300)(columns, rows);
  return create(GetMoveOptionsResponseSchema, {
    movementLeftDft: 300,
    reachable: walk.reachable.filter((s) => !past(s)),
    refused: within(columns, rows, 300)
      .filter((at) => past(at) || behind(at.col, at.row))
      .map((at) =>
        create(RefusedSquareSchema, {
          ...at,
          reason: past(at) ? MoveRefusal.ENEMY : MoveRefusal.WALL,
        }),
      ),
  });
};

/** A long jump's answer: only where it can land. */
const jumpAnswer = (limit: number) => (columns: number, rows: number) =>
  create(GetMoveOptionsResponseSchema, {
    movementLeftDft: 300,
    reachable: reached(columns, rows, limit),
  });

/** Squares before the walls, behind them on both maps, and off the smaller or both. */
const TAPS = [
  [3, 2],
  [1, 1],
  [5, 2],
  [2, 3],
  [6, 2],
  [2, 4],
  [7, 5],
  [-1, 2],
  [-2, -2],
] as const;

interface Read {
  readonly jumping: boolean;
  readonly answer?: (columns: number, rows: number) => GetMoveOptionsResponse;
  readonly failed?: boolean;
  /** The long jump's limit. */
  readonly limit?: number;
}

/** What the page shows tap by tap on a map of that size, with what was read of it. */
async function seenOn(columns: number, rows: number, read: Read) {
  const t = await page(columns, rows, true, null);
  const ref = t.fixture.componentRef;
  const limit = read.limit ?? 300;
  ref.setInput(
    'jumps',
    create(JumpLimitsSchema, {
      longRunningDft: limit,
      longStandingDft: limit,
      runningStart: true,
    }),
  );
  if (read.jumping) {
    await t.jumpMode();
  }
  ref.setInput('options', read.answer?.(columns, rows) ?? null);
  ref.setInput('optionsFailed', !!read.failed);
  await t.fixture.whenStable();
  const seen = [];
  for (const [col, row] of TAPS) {
    seen.push({ col, row, ...(await t.tap(col, row)) });
  }
  TestBed.resetTestingModule();
  return seen;
}

async function page(
  columns: number,
  rows: number,
  fog = true,
  given: GetMoveOptionsResponse | null = options,
  who = me,
) {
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
    chosen: fixture.componentInstance['frame'](),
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
  // jsdom has its own `offsetWidth` and `offsetHeight`: they go back after each test.
  const measured = ['offsetWidth', 'offsetHeight'] as const;
  const own = measured.map(
    (name) => [name, Object.getOwnPropertyDescriptor(HTMLElement.prototype, name)] as const,
  );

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
    for (const [name, was] of own) {
      if (was) {
        Object.defineProperty(HTMLElement.prototype, name, was);
      } else {
        Reflect.deleteProperty(HTMLElement.prototype, name);
      }
    }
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

  it('says a square behind a wall the same on two maps, inside and past the circle', async () => {
    for (const left of [150, 300]) {
      const read = { jumping: false, answer: walkAnswer(left) };
      const seen = await seenOn(6, 4, read);
      expect(seen).toEqual(await seenOn(12, 8, read));
      for (const { col, row, go, words } of seen.filter((s) => behind(s.col, s.row))) {
        expect(go).toBe(true);
        expect(words).toContain(
          lineLengthDft(me, { col, row }) > left ? 'Longe demais' : 'Sem caminho reto',
        );
      }
    }
  });

  it('says a square not known that the answer refuses for an enemy has no way to it, on two maps', async () => {
    const read = { jumping: false, answer: enemyAnswer };
    const seen = await seenOn(6, 4, read);
    const large = await seenOn(12, 8, read);
    expect(large).toEqual(seen);
    const words = (col: number, row: number) =>
      large.find((s) => s.col === col && s.row === row)!.words;
    expect(words(6, 2)).toContain('Sem caminho reto');
    // A square the character knows keeps the server's reason.
    expect(words(5, 2)).toContain('Inimigo no caminho');
  });

  it('says a space with one square not known has no way to it, walking and jumping', async () => {
    const who = { ...me, spaceSquares: 2 };
    const refused = [
      [3, 2],
      [5, 2],
    ].map(([col, row]) => create(RefusedSquareSchema, { col, row, reason: MoveRefusal.ENEMY }));
    const answer = create(GetMoveOptionsResponseSchema, { movementLeftDft: 300, refused });
    const t = await page(12, 8, true, answer, who);
    await t.tap(3, 2);
    expect(t.status()).toContain('Inimigo no caminho');
    await t.tap(5, 2);
    expect(t.status()).toContain('Sem caminho reto');
    t.fixture.componentRef.setInput(
      'encounter',
      encounter({
        gridColumns: 12,
        gridRows: 8,
        combatants: [who, combatant({ id: 'g', label: 'Goblin', col: 5, row: 2 })],
      }),
    );
    await t.jumpMode();
    await t.tap(5, 2);
    expect(t.status()).toContain('Sem caminho');
    expect(t.status()).not.toContain('Ocupado');
  });

  it('judges no square of two maps before the answer or after a failed read', async () => {
    for (const jumping of [false, true]) {
      for (const failed of [false, true]) {
        const seen = await seenOn(6, 4, { jumping, failed });
        expect(seen).toEqual(await seenOn(12, 8, { jumping, failed }));
        for (const { go, words } of seen) {
          expect(go).toBe(false);
          expect(words).not.toContain('Sem caminho');
        }
      }
    }
  });

  it('does not offer a jump through a wall, on two maps, inside and past the limit', async () => {
    for (const limit of [100, 200]) {
      const read = { jumping: true, answer: jumpAnswer(limit), limit };
      const seen = await seenOn(6, 4, read);
      expect(seen).toEqual(await seenOn(12, 8, read));
      for (const { col, row, go, words } of seen.filter((s) => behind(s.col, s.row))) {
        expect(go).toBe(true);
        expect(words).toContain(
          lineLengthDft(me, { col, row }) > limit
            ? 'Longe demais'
            : 'Um salto não atravessa parede.',
        );
      }
    }
  });

  it('says a creature seen where a jump would land is in the way', async () => {
    const t = await page(12, 8, true, jumpAnswer(300)(12, 8));
    t.fixture.componentRef.setInput(
      'encounter',
      encounter({
        gridColumns: 12,
        gridRows: 8,
        combatants: [me, combatant({ id: 'g', label: 'Goblin', col: 5, row: 2 })],
      }),
    );
    await t.jumpMode();
    await t.tap(5, 2);
    expect(t.status()).toContain('Ocupado');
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
