import { create as protoCreate } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { describe, expect, it } from 'vitest';

import { MapPointKind, MapPointSchema } from '../../../gen/meurpg/maps/v1/maps_pb';
import { textOf } from '../../core/format/text-testing';
import { mapToken } from '../../core/maps/maps-testing';
import { decodeVision, type Vision } from '../../core/maps/vision';
import { stubFullscreen } from '../../core/ui/fullscreen-testing';
import { visionResponse } from '../../core/maps/vision-testing';
import { type MapMove, MapView } from '../map-view/map-view';
import { FogMap } from './fog-map';

/** A grid with the same part seen (3 x 2 squares) from (`col`, `row`). */
interface World {
  readonly columns: number;
  readonly rows: number;
  readonly col: number;
  readonly row: number;
}
const CORNER: World = { columns: 5, rows: 4, col: 0, row: 0 };
const MIDDLE: World = { columns: 40, rows: 30, col: 17, row: 11 };

function seen(world: World, wide = 3, tall = 2): Vision {
  const rows = Array.from({ length: world.rows }, (_, r) =>
    Array.from({ length: world.columns }, (_, c) =>
      r >= world.row && r < world.row + tall && c >= world.col && c < world.col + wide ? 'B' : '.',
    ).join(''),
  );
  return decodeVision(visionResponse(rows));
}

/** Marks near each side of what was seen. */
const marks = (world: World) =>
  [
    [0, 0],
    [2, 0],
    [1, 1],
  ].map(([dc, dr], n) =>
    protoCreate(MapPointSchema, {
      id: `m${n}`,
      name: `Marco ${n}`,
      kind: MapPointKind.SCENE,
      revealed: true,
      xBp: Math.round(((world.col + dc + 0.5) / world.columns) * 10000),
      yBp: Math.round(((world.row + dr + 0.5) / world.rows) * 10000),
    }),
  );

/** Pensantus on the square `dc`, `dr` of what was seen. */
const token = (world: World, dc = 0, dr = 0) =>
  mapToken('p', 'Pensantus', {
    mine: true,
    xBp: Math.round(((world.col + dc + 0.5) / world.columns) * 10000),
    yBp: Math.round(((world.row + dr + 0.5) / world.rows) * 10000),
  });

function create(world: World, inputs: Record<string, unknown> = {}) {
  const fixture = TestBed.createComponent(FogMap);
  const set = (name: string, value: unknown) => fixture.componentRef.setInput(name, value);
  set('imageWidth', world.columns * 40);
  set('imageHeight', world.rows * 40);
  set('vision', seen(world));
  set('tokens', [token(world)]);
  for (const [name, value] of Object.entries(inputs)) {
    set(name, value);
  }
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const view = () => fixture.debugElement.query(By.directive(MapView)).componentInstance as MapView;
  const size = (width: number, height: number) => {
    view()['size'].set({ width, height });
    fixture.detectChanges();
  };
  /** Where the square `dc`, `dr` of what was seen starts on screen, and its side, in pixels. */
  const place = (dc = 0, dr = 0) => {
    const board = el.querySelector<HTMLElement>('.mv__board')!.style;
    const stage = el.querySelector<HTMLElement>('.mv__stage')!.style.transform;
    // The browser writes `translate(5px)` where y is 0.
    const [, x, y, scale] = stage
      .match(/translate\(([^p]+)px(?:, ([^p]+)px)?\) scale\(([^)]+)\)/)!
      .map((n) => Number(n ?? 0));
    const { width, height } = view()['size']();
    const along = (start: string, extent: string, at: number, of: number, px: number) =>
      (parseFloat(start) / 100 + (at / of) * (parseFloat(extent) / 100)) * px * scale;
    return [
      x + along(board.left, board.width, world.col + dc, world.columns, width),
      y + along(board.top, board.height, world.row + dr, world.rows, height),
      (parseFloat(board.width) / 100 / world.columns) * width * scale,
    ].map((n) => Math.round(n * 10) / 10);
  };
  const button = (name: string) => el.querySelector<HTMLButtonElement>(`[aria-label="${name}"]`)!;
  const tools = () =>
    Array.from(el.querySelectorAll<HTMLButtonElement>('.fm__zoom button'), (b) => [
      b.getAttribute('aria-label'),
      textOf(b),
      b.disabled,
    ]);
  const see = (vision: Vision) => {
    fixture.componentRef.setInput('vision', vision);
    fixture.detectChanges();
  };
  const wheel = (deltaY: number) => {
    el.querySelector('.mv')!.dispatchEvent(new WheelEvent('wheel', { deltaY }));
    fixture.detectChanges();
  };
  const off = (name: string) => button(name).disabled;
  const press = (name: string) => {
    button(name).click();
    fixture.detectChanges();
  };
  const drag = (dx: number, dy: number) => {
    const surface = el.querySelector<HTMLElement>('.mv')!;
    surface.setPointerCapture = () => undefined;
    const fire = (type: string, x: number, y: number) =>
      surface.dispatchEvent(
        Object.assign(new Event(type, { bubbles: true }), {
          pointerId: 1,
          button: 0,
          pointerType: 'mouse',
          clientX: x,
          clientY: y,
        }),
      );
    fire('pointerdown', 300, 200);
    fire('pointermove', 300 + dx, 200 + dy);
    fire('pointerup', 300 + dx, 200 + dy);
    fixture.detectChanges();
  };
  /** A click of the mouse on a point of the frame. */
  const tap = (x: number, y: number) => {
    const surface = el.querySelector<HTMLElement>('.mv')!;
    const { width, height } = view()['size']();
    surface.getBoundingClientRect = () => ({ left: 0, top: 0, width, height }) as DOMRect;
    for (const type of ['pointerdown', 'pointerup']) {
      surface.dispatchEvent(
        Object.assign(new Event(type, { bubbles: true }), {
          pointerId: 1,
          button: 0,
          pointerType: 'mouse',
          clientX: x,
          clientY: y,
        }),
      );
    }
    fixture.detectChanges();
  };
  return { fixture, el, view, size, place, tools, press, drag, tap, see, wheel, off };
}

describe("FogMap, a player's map with fog", () => {
  /** Everything a player can read of the frame, the limits and the zoom, in one world. */
  function walk(world: World) {
    const map = create(world, { points: marks(world) });
    map.size(600, 440);
    const steps: unknown[] = [[map.place(), map.tools()]];
    for (let n = 0; n < 12; n++) {
      map.press('Ampliar');
      steps.push([map.place(), map.tools()]);
    }
    map.drag(5000, 5000);
    steps.push(map.place());
    map.drag(-9000, -9000);
    steps.push(map.place());
    map.press('Ajustar ao que você já viu');
    steps.push([map.place(), map.tools()]);
    const labels = Array.from(map.el.querySelectorAll('[aria-label]'), (e) =>
      e.getAttribute('aria-label'),
    );
    const frame = map.el.querySelector<HTMLElement>('.fm__stage')!.getAttribute('style');
    const sides = Array.from(map.el.querySelectorAll('.lbl'), (l) => l.getAttribute('data-side'));
    return { steps, labels, sides, frame, text: textOf(map.el) };
  }

  it('has the same frame, limits, zoom steps and words whatever the size of the map', () => {
    expect(walk(CORNER)).toEqual(walk(MIDDLE));
  });

  it('names "Não visto" for a map all of which was seen, which the window shows black around', () => {
    const all = create({ columns: 3, rows: 2, col: 0, row: 0 });
    expect(textOf(all.el)).toContain('Não visto');
  });

  it('opens two squares past what was seen, and lets no square be larger than 88 px', () => {
    const map = create(CORNER);
    map.size(600, 440);
    // 3 x 2 seen: a window of 7 x 6, fitted in the frame.
    const [x, y, side] = map.place();
    expect(side).toBeCloseTo(440 / 6, 1);
    expect(x).toBeCloseTo(300 - 1.5 * side, 0);
    expect(y).toBeCloseTo(2 * side, 0);
    for (let n = 0; n < 12; n++) {
      map.press('Ampliar');
    }
    expect(map.place()[2]).toBe(88);
  });

  it('draws nothing of the shape of the map before the vision arrives', () => {
    const shapeless = (world: World) =>
      create(world, { vision: null, status: 'loading' })
        .el.querySelector<HTMLElement>('.fm__stage')!
        .getAttribute('style');
    expect(shapeless(CORNER)).toBe(shapeless({ ...MIDDLE, rows: 60 }));
  });

  it('follows what is newly seen until the view is touched, then keeps every square in place', () => {
    for (const world of [CORNER, MIDDLE]) {
      const wider = { ...world, columns: Math.max(world.columns, world.col + 9) };
      const followed = create(wider);
      followed.size(600, 440);
      const before = followed.place();
      followed.fixture.componentRef.setInput('vision', seen(wider, 9));
      followed.fixture.detectChanges();
      expect(followed.place()).not.toEqual(before);

      const kept = create(wider);
      kept.size(600, 440);
      kept.press('Ampliar');
      const held = kept.place();
      kept.fixture.componentRef.setInput('vision', seen(wider, 9));
      kept.fixture.detectChanges();
      expect(kept.place()).toEqual(held);
      kept.press('Ajustar ao que você já viu');
      expect(kept.tools()[2]).toEqual(['Ajustar ao que você já viu', 'fit_screen Ajustar', true]);
    }
  });

  const FIT = 'Ajustar ao que você já viu';

  it('counts the wheel and "Centrar" on a character as touching the view, and a drag of it', () => {
    const map = create(MIDDLE);
    map.size(600, 440);
    map.wheel(-100);
    expect(map.off(FIT)).toBe(false);
    map.press(FIT);
    map.fixture.componentInstance['goTo'](token(MIDDLE));
    map.fixture.detectChanges();
    expect(map.off(FIT)).toBe(false);
    const held = map.place();
    map.drag(-30, 0);
    expect(map.place()).not.toEqual(held);
  });

  it('keeps following through what leaves the view as it was', () => {
    const wider = { ...MIDDLE, columns: 40 };
    const map = create(wider);
    map.size(600, 440);
    map.drag(30, 20);
    map.wheel(100);
    expect(map.off(FIT)).toBe(true);
    const before = map.place();
    map.see(seen(wider, 9));
    expect(map.place()).not.toEqual(before);

    // 700 x 600 with 3 x 2 seen: the fitted squares are 88 px already, so "Centrar" has nowhere to go.
    const most = create(MIDDLE);
    most.size(704, 600);
    most.fixture.componentInstance['goTo'](token(MIDDLE));
    most.fixture.detectChanges();
    expect(most.off(FIT)).toBe(true);
  });

  it('is untouched again at the fitted view, and follows what is newly seen', () => {
    const wider = { ...MIDDLE, columns: 40 };
    const map = create(wider);
    map.size(600, 440);
    map.press('Ampliar');
    map.press('Reduzir');
    expect([map.off('Reduzir'), map.off(FIT)]).toEqual([true, true]);
    const before = map.place();
    map.see(seen(wider, 9));
    expect(map.place()).not.toEqual(before);
  });

  it('turns "Ampliar" and "Reduzir" off at their ends, whatever the float noise', () => {
    const map = create(CORNER, { vision: seen(CORNER, 0), tokens: [] });
    map.size(444, 440);
    expect(map.off('Ampliar')).toBe(true);

    const back = create(MIDDLE);
    back.size(450, 440);
    back.press('Ampliar');
    back.press('Reduzir');
    back.fixture.componentRef.setInput('tokens', [token(MIDDLE)]);
    back.fixture.detectChanges();
    expect(back.off('Reduzir')).toBe(true);
  });

  /** What each side of the window gains, and the drag that takes the view to that side's limit. */
  const SIDES = [
    ['west', [5000, 0], seen({ ...MIDDLE, col: MIDDLE.col - 6 }, 9)],
    ['east', [-5000, 0], seen(MIDDLE, 9)],
    ['north', [0, 5000], seen({ ...MIDDLE, row: MIDDLE.row - 5 }, 3, 7)],
    ['south', [0, -5000], seen(MIDDLE, 3, 7)],
  ] as const;
  const same = (a: number[], b: number[]) => a.forEach((n, i) => expect(n).toBeCloseTo(b[i], 0));

  for (const [side, , grown] of SIDES) {
    for (const zoom of ['at scale 1', 'at a limit of the pan']) {
      it(`keeps every square in place when the window grows ${side}, the view touched ${zoom}`, () => {
        const limits = zoom === 'at scale 1' ? [null] : SIDES.map(([, drag]) => drag);
        for (const limit of limits) {
          const map = create(MIDDLE);
          map.size(600, 440);
          map.press('Ampliar');
          if (limit) {
            map.press('Ampliar');
            map.press('Ampliar');
            map.drag(limit[0], limit[1]);
          } else {
            map.press('Reduzir');
          }
          const held = map.place();
          map.see(grown);
          same(map.place(), held);

          map.press(FIT);
          const fresh = create(MIDDLE, { vision: grown });
          fresh.size(600, 440);
          same(map.place(), fresh.place());
          TestBed.resetTestingModule();
        }
      });
    }
  }

  it('moves a token by a quarter of a square with an arrow, a whole one with Shift, without touching the view', () => {
    for (const world of [CORNER, MIDDLE]) {
      const map = create(world, { onlyToken: 'p' });
      map.size(600, 440);
      const moves: MapMove[] = [];
      map.fixture.componentInstance.moved.subscribe((m) => moves.push(m));
      for (const shiftKey of [false, true]) {
        for (const type of ['keydown', 'keyup']) {
          map.el
            .querySelector('[data-item="token:p"]')!
            .dispatchEvent(new KeyboardEvent(type, { key: 'ArrowDown', shiftKey, bubbles: true }));
          map.fixture.detectChanges();
        }
        // The parent has not answered: the next key starts from the token it still holds.
        map.fixture.componentRef.setInput('tokens', [token(world)]);
        map.fixture.detectChanges();
      }
      const { xBp, yBp } = token(world);
      const down = (squares: number) => [xBp, Math.round(yBp + (squares * 10000) / world.rows)];
      expect(moves.map((m) => [m.xBp, m.yBp])).toEqual([down(0.25), down(1)]);
      expect(map.off(FIT)).toBe(true);
    }
  });

  it('tells a tap on a square not seen with its square, and one past the grid as at its edge', () => {
    const taps = (world: World, dc: number, dr: number) => {
      const map = create(world);
      map.size(600, 440);
      const told: { xBp: number; yBp: number }[] = [];
      map.fixture.componentInstance.emptyClick.subscribe((at) => told.push(at));
      const [x, y, side] = map.place(dc, dr);
      map.tap(x + side / 2, y + side / 2);
      return told;
    };
    const [inside] = taps(MIDDLE, 0, -1);
    expect([
      Math.floor((inside.xBp / 10000) * MIDDLE.columns),
      Math.floor((inside.yBp / 10000) * MIDDLE.rows),
    ]).toEqual([MIDDLE.col, MIDDLE.row - 1]);
    expect(taps(CORNER, -1, 0).map((at) => at.xBp)).toEqual([0]);
  });

  it('keeps a square its size and place when the frame grows after a touch', () => {
    const map = create(MIDDLE, { vision: seen(MIDDLE, 9) });
    map.size(600, 440);
    for (let n = 0; n < 4; n++) {
      map.press('Ampliar');
    }
    const [x, y, side] = map.place();
    map.size(700, 500);
    const after = map.place();
    expect(after[0]).toBeCloseTo(x + 50, 0);
    expect(after[1]).toBeCloseTo(y + 30, 0);
    expect(after[2]).toBeCloseTo(side, 0);
  });

  it('keeps the frame in full screen, and fits it to the screen', () => {
    const screen = stubFullscreen(true);
    try {
      const map = create(CORNER);
      map.size(600, 440);
      screen.enter(map.fixture.nativeElement as HTMLElement);
      map.fixture.detectChanges();
      map.size(1280, 800);
      const frame = map.el.querySelector<HTMLElement>('.fm__stage')!;
      expect(map.el.querySelector('[aria-label="Sair da tela cheia"]')).not.toBeNull();
      expect(frame.classList).toContain('fm__stage--window');
      expect(frame.style.aspectRatio).toBe('');
      expect(map.place()[2]).toBe(88);
    } finally {
      screen.restore();
    }
  });

  it('opens on a spot the screen gives, as near as the largest square lets it', () => {
    const map = create(MIDDLE, { openAt: { xBp: 4400, yBp: 3800 } });
    map.size(600, 440);
    expect(map.place()[2]).toBe(88);
    expect(map.tools()[2][2]).toBe(false);
  });

  it('leaves the master, "Ver como", the table screen, "Mover" and a map without fog as the picture is', () => {
    const noFog = { vision: { ...seen(CORNER), fogEnabled: false } };
    const moving = { chipsAndCaption: false };
    const others = [{ isMaster: true }, { forCharacter: 'p' }, { tools: false }, moving, noFog];
    for (const inputs of others) {
      const map = create(CORNER, inputs);
      map.size(600, 440);
      const frame = map.el.querySelector<HTMLElement>('.fm__stage')!;
      expect(frame.style.aspectRatio).toBe('200 / 160');
      expect(map.el.querySelector<HTMLElement>('.mv')!.style.aspectRatio).toBe('200 / 160');
      expect(map.el.querySelector<HTMLElement>('.mv__board')?.style.width ?? '').toBe('');
      expect(map.el.querySelector('[aria-label="Ajustar ao que você já viu"]')).toBeNull();
      if (!('tools' in inputs)) {
        map.press('Ampliar');
        expect(map.off('Ajustar à tela')).toBe(false);
        map.press('Ajustar à tela');
        expect(map.off('Reduzir')).toBe(true);
      }
    }
  });
});
