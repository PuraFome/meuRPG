import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { describe, expect, it } from 'vitest';

import { textOf } from '../../core/format/text-testing';
import { mapToken } from '../../core/maps/maps-testing';
import { decodeVision, type Vision } from '../../core/maps/vision';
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

function seen(world: World, wide = 3): Vision {
  const rows = Array.from({ length: world.rows }, (_, r) =>
    Array.from({ length: world.columns }, (_, c) =>
      r >= world.row && r < world.row + 2 && c >= world.col && c < world.col + wide ? 'B' : '.',
    ).join(''),
  );
  return decodeVision(visionResponse(rows));
}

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
  return { fixture, el, view, size, place, tools, press, drag };
}

describe("FogMap, a player's map with fog", () => {
  /** Everything a player can read of the frame, the limits and the zoom, in one world. */
  function walk(world: World) {
    const map = create(world);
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
    return { steps, labels, frame, text: textOf(map.el) };
  }

  it('has the same frame, limits, zoom steps and words whatever the size of the map', () => {
    expect(walk(CORNER)).toEqual(walk(MIDDLE));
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

  it('counts a drag, the wheel and "Centrar" on a character as touching the view', () => {
    const fit = 'Ajustar ao que você já viu';
    const off = (map: ReturnType<typeof create>) => map.tools()[2][2];
    const map = create(MIDDLE);
    map.size(600, 440);
    expect(off(map)).toBe(true);
    map.drag(30, 0);
    expect(off(map)).toBe(false);
    map.press(fit);
    map.el.querySelector('.mv')!.dispatchEvent(new WheelEvent('wheel', { deltaY: -100 }));
    map.fixture.detectChanges();
    expect(off(map)).toBe(false);
    map.press(fit);
    map.fixture.componentInstance['goTo'](token(MIDDLE));
    map.fixture.detectChanges();
    expect(off(map)).toBe(false);
  });

  it('moves the own token by a square with the arrows and drops it only on a square seen', () => {
    for (const world of [CORNER, MIDDLE]) {
      const map = create(world, { onlyToken: 'p' });
      map.size(600, 440);
      const moves: MapMove[] = [];
      map.fixture.componentInstance.moved.subscribe((m) => moves.push(m));
      const key = (type: string, name: string) => {
        map.el
          .querySelector('[data-item="token:p"]')!
          .dispatchEvent(new KeyboardEvent(type, { key: name, bubbles: true }));
        map.fixture.detectChanges();
      };
      // Up and left of the first square seen is not seen, in the grid or past it.
      for (const name of ['ArrowUp', 'ArrowLeft']) {
        key('keydown', name);
        key('keyup', name);
      }
      expect(moves).toEqual([]);
      key('keydown', 'ArrowRight');
      key('keyup', 'ArrowRight');
      expect(moves.map((m) => Math.floor((m.xBp / 10000) * world.columns))).toEqual([
        world.col + 1,
      ]);
      expect(map.tools()[2][2]).toBe(false);
    }
  });

  it('opens on a spot the screen gives, as near as the largest square lets it', () => {
    const map = create(MIDDLE, { openAt: { xBp: 4400, yBp: 3800 } });
    map.size(600, 440);
    expect(map.place()[2]).toBe(88);
    expect(map.tools()[2][2]).toBe(false);
  });

  it('leaves the master, "Ver como" and the table screen with the shape of the picture', () => {
    for (const inputs of [{ isMaster: true }, { forCharacter: 'p' }, { tools: false }]) {
      const map = create(CORNER, inputs);
      map.size(600, 440);
      const frame = map.el.querySelector<HTMLElement>('.fm__stage')!;
      expect(frame.style.aspectRatio).toBe('200 / 160');
      expect(map.el.querySelector<HTMLElement>('.mv')!.style.aspectRatio).toBe('200 / 160');
      expect(map.el.querySelector<HTMLElement>('.mv__board')?.style.width ?? '').toBe('');
      expect(map.el.querySelector('[aria-label="Ajustar ao que você já viu"]')).toBeNull();
    }
  });
});
