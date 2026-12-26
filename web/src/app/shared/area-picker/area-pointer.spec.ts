import { signal } from '@angular/core';

import { type AreaPick, samePick } from '../../core/combat/area-flow';
import { AreaPointer } from './area-pointer';

/** Each square is 20 px, and a touch chooses the square `lift` pixels above itself. */
const SQ = 20;
const at = (col: number, row: number): AreaPick => ({ kind: 'point', square: { col, row } });

function setup() {
  const hover = signal<AreaPick | null>(null);
  let placed: AreaPick | null = null;
  const places: (AreaPick | null)[] = [];
  let confirms = 0;
  const pointer = new AreaPointer({
    readOnly: () => false,
    pickUnder: (e, lift) => at(Math.floor(e.clientX / SQ), Math.floor((e.clientY - lift) / SQ)),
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
  const event = (x: number, y: number, kind: string) =>
    ({
      pointerType: kind,
      pointerId: 1,
      clientX: x,
      clientY: y,
      button: 0,
      currentTarget: {
        getBoundingClientRect: () => ({ left: 0, top: 0, width: 400, height: 400 }),
      },
    }) as unknown as PointerEvent;
  return {
    pointer,
    hover,
    places,
    confirms: () => confirms,
    down: (x: number, y: number, kind = 'touch') => pointer.down(event(x, y, kind)),
    move: (x: number, y: number, kind = 'touch') => pointer.move(event(x, y, kind)),
    up: (x: number, y: number, kind = 'touch') => pointer.up(event(x, y, kind)),
  };
}

/** The middle of a square. */
const X = 6 * SQ + 10;
const Y = 8 * SQ + 10;

describe('AreaPointer', () => {
  it('a still tap chooses the square under the finger, with no lift and no dotted line', () => {
    const t = setup();
    t.down(X, Y);
    expect(t.hover()).toEqual(at(6, 8));
    expect(t.pointer.finger()).toBeNull();
    t.up(X, Y);
    expect(t.places).toEqual([at(6, 8)]);
  });

  it('a second still tap on the same square confirms that square and no other', () => {
    const t = setup();
    t.down(X, Y);
    t.up(X, Y);
    t.down(X, Y);
    t.up(X, Y);
    expect(t.places).toEqual([at(6, 8)]);
    expect(t.confirms()).toBe(1);
  });

  it('a tap that trembles up to 8 px stays a tap', () => {
    const t = setup();
    t.down(X, Y);
    t.move(X + 8, Y);
    expect(t.pointer.finger()).toBeNull();
    expect(t.hover()).toEqual(at(6, 8));
    t.up(X, Y + 8);
    expect(t.places).toEqual([at(6, 8)]);
  });

  it('past 8 px it drags: the template follows 44 px above the finger, with the dotted line', () => {
    const t = setup();
    t.down(X, Y);
    t.move(X + 40, Y);
    expect(t.pointer.finger()).not.toBeNull();
    expect(t.hover()).toEqual(at(8, 6));
    t.up(X + 40, Y);
    expect(t.places).toEqual([at(8, 6)]);
    expect(t.pointer.finger()).toBeNull();
  });

  it('a drag that comes back stays a drag to the end of the touch', () => {
    const t = setup();
    t.down(X, Y);
    t.move(X + 40, Y);
    t.move(X, Y);
    expect(t.pointer.finger()).not.toBeNull();
    t.up(X, Y);
    expect(t.places).toEqual([at(6, 6)]);
  });

  it('after a drag, a tap on the square where the area stands confirms it', () => {
    const t = setup();
    t.down(X, Y);
    t.move(X + 40, Y);
    t.up(X + 40, Y);
    t.down(8 * SQ + 10, 6 * SQ + 10);
    t.up(8 * SQ + 10, 6 * SQ + 10);
    expect(t.confirms()).toBe(1);
  });

  it('the pen is the same', () => {
    const t = setup();
    t.down(X, Y, 'pen');
    t.up(X, Y, 'pen');
    expect(t.places).toEqual([at(6, 8)]);
    t.down(X, Y, 'pen');
    t.move(X + 40, Y, 'pen');
    t.up(X + 40, Y, 'pen');
    expect(t.places.at(-1)).toEqual(at(8, 6));
  });

  it('a cancelled drag places nothing, and the next touch starts still', () => {
    const t = setup();
    t.down(X, Y);
    t.move(X + 40, Y);
    t.pointer.cancel();
    expect(t.hover()).toBeNull();
    expect(t.pointer.finger()).toBeNull();
    t.up(X + 40, Y);
    expect(t.places).toEqual([]);
    t.down(X, Y);
    t.up(X, Y);
    expect(t.places).toEqual([at(6, 8)]);
  });
});
