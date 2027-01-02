import { signal } from '@angular/core';

import { type AreaPick, samePick } from '../../core/combat/area-flow';
import { AreaPointer } from './area-pointer';

/** Each square is 20 px. */
const SQ = 20;
const at = (col: number, row: number): AreaPick => ({ kind: 'point', square: { col, row } });

function setup() {
  const hover = signal<AreaPick | null>(null);
  let placed: AreaPick | null = null;
  const places: (AreaPick | null)[] = [];
  let confirms = 0;
  const pointer = new AreaPointer({
    readOnly: () => false,
    pickUnder: (e) => at(Math.floor(e.clientX / SQ), Math.floor(e.clientY / SQ)),
    hover,
    setHover: (pick) => hover.set(pick),
    tap: (pick) => {
      if (samePick(pick, placed)) {
        confirms++;
        return;
      }
      placed = pick;
      places.push(pick);
    },
  });
  const event = (x: number, y: number, kind: string | undefined) =>
    ({
      pointerType: kind,
      pointerId: 1,
      clientX: x,
      clientY: y,
      button: 0,
    }) as unknown as PointerEvent;
  return {
    pointer,
    hover,
    places,
    confirms: () => confirms,
    down: (x: number, y: number, kind = 'touch') => pointer.down(event(x, y, kind)),
    move: (x: number, y: number, kind = 'touch') => pointer.move(event(x, y, kind)),
    up: (x: number, y: number, kind = 'touch') => pointer.up(event(x, y, kind)),
    click: (x: number, y: number, kind: string | undefined = 'touch') =>
      pointer.click(event(x, y, kind)),
    /** A click with no pointerType, as older Safari sends it. */
    bare: (x: number, y: number) => pointer.click(event(x, y, undefined)),
  };
}

/** The middle of a square. */
const X = 6 * SQ + 10;
const Y = 8 * SQ + 10;

describe('AreaPointer', () => {
  it("a finger chooses on the browser's click alone, and shows nothing before it", () => {
    const t = setup();
    t.down(X, Y);
    t.move(X, Y);
    t.up(X, Y);
    expect(t.hover()).toBeNull();
    expect(t.places).toEqual([]);
    t.click(X, Y);
    expect(t.places).toEqual([at(6, 8)]);
  });

  it('a second tap on the same square confirms that square and no other', () => {
    const t = setup();
    for (let i = 0; i < 2; i++) {
      t.down(X, Y);
      t.click(X, Y);
    }
    expect(t.places).toEqual([at(6, 8)]);
    expect(t.confirms()).toBe(1);
  });

  it('a pan, which the browser ends with no click, chooses nothing', () => {
    const t = setup();
    t.down(X, Y);
    t.move(X + 40, Y);
    t.pointer.cancel();
    expect(t.places).toEqual([]);
  });

  it('a click with no pointerType takes the one of the last pointerdown', () => {
    const t = setup();
    t.down(X, Y, 'pen');
    t.up(X, Y, 'pen');
    t.bare(X, Y);
    expect(t.places).toEqual([at(6, 8)]);
    t.down(X, Y, 'mouse');
    t.bare(X + SQ, Y);
    expect(t.places).toHaveLength(1);
  });

  it('the mouse chooses on the release, and its click adds nothing', () => {
    const t = setup();
    t.move(X, Y, 'mouse');
    expect(t.hover()).toEqual(at(6, 8));
    t.down(X, Y, 'mouse');
    t.up(X, Y, 'mouse');
    t.click(X, Y, 'mouse');
    expect(t.places).toEqual([at(6, 8)]);
    expect(t.confirms()).toBe(0);
  });
});
