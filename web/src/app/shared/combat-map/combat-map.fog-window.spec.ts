import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { combatant, spellZone } from '../../core/combat/combat-testing';
import { zoneView, type ZoneView } from '../../core/combat/zones';
import { decodeVision, type Vision } from '../../core/maps/vision';
import { visionResponse } from '../../core/maps/vision-testing';
import { CombatMap, type TokenDrop } from './combat-map';
import { ZoneLayer } from './zone-layer/zone-layer';

/** Two maps of different size on which the same squares were seen: the window is `col -1..8, row -1..6`. */
const MAPS = [
  [8, 6],
  [20, 12],
] as const;
const VIEW = { col: -1, row: -1, cols: 10, rows: 8 };
/** 100 px a square of the window. */
const PX = 100;

const seen = (columns: number, rows: number): Vision =>
  decodeVision(
    visionResponse(
      Array.from({ length: rows }, (_, r) =>
        Array.from({ length: columns }, (_, c) =>
          c >= 1 && c <= 6 && r >= 1 && r <= 4 ? 'B' : '.',
        ).join(''),
      ),
    ),
  );

const me = combatant({ id: 'p', label: 'Pensantus', col: 2, row: 2 });
const big = combatant({ id: 'p', label: 'Pensantus', col: 2, row: 2, spaceSquares: 2 });

function setup([columns, rows]: readonly [number, number], mover = me) {
  TestBed.resetTestingModule();
  const fixture = TestBed.createComponent(CombatMap);
  const ref = fixture.componentRef;
  ref.setInput('image', { url: 'map.png', width: columns * 60, height: rows * 60 });
  ref.setInput('columns', columns);
  ref.setInput('rows', rows);
  ref.setInput('fog', seen(columns, rows));
  ref.setInput('combatants', [mover]);
  ref.setInput('windowed', true);
  ref.setInput('ownMoveId', 'p');
  const drops: TokenDrop[] = [];
  fixture.componentInstance.tokenDrop.subscribe((d) => drops.push(d));
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const surface = el.querySelector<HTMLElement>('.cm__surface')!;
  surface.getBoundingClientRect = () =>
    ({ left: 0, top: 0, width: VIEW.cols * PX, height: VIEW.rows * PX }) as DOMRect;
  const token = () => el.querySelector<HTMLElement>('[data-id="p"]')!;
  const send = (type: string, col: number, row: number) => {
    const event = new MouseEvent(type, {
      bubbles: true,
      clientX: (col - VIEW.col + 0.5) * PX,
      clientY: (row - VIEW.row + 0.5) * PX,
    });
    Object.defineProperty(event, 'pointerId', { value: 1 });
    token().dispatchEvent(event);
    fixture.detectChanges();
  };
  const drag = (col: number, row: number) => {
    send('pointerdown', mover.col, mover.row);
    send('pointermove', col, row);
    send('pointerup', col, row);
  };
  const key = (k: string) => {
    surface.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
    fixture.detectChanges();
  };
  return { el, token, send, drag, key, drops };
}

/** A box given in percent of the grid's drawing, in percent of the window. */
function inFrame(el: HTMLElement, axis: 'left' | 'top', size: 'width' | 'height', own: string) {
  const board = el.querySelector<HTMLElement>('.cm__board')!.style;
  return parseFloat(board[axis]) + (parseFloat(own) * parseFloat(board[size])) / 100;
}

describe('CombatMap in a window', () => {
  it('draws the grid lines over the whole window, whatever the size of the map', () => {
    const [small, large] = MAPS.map((map) =>
      setup(map).el.querySelector('.cm__grid path')!.getAttribute('d'),
    );
    expect(small).toBe(large);
    // From the window's first corner to its last, past the grid's sides.
    expect(small).toMatch(/^M-1 -1V7M0 -1V7.*M-1 7H9$/);
  });

  for (const map of MAPS) {
    describe(`a drag on a ${map[0]} x ${map[1]} map`, () => {
      it('drops on a square seen, and on none not seen, past the edge or inside', () => {
        const t = setup(map);
        t.drag(-1, 2);
        t.drag(0, 2);
        t.drag(8, 6);
        expect(t.drops).toEqual([]);
        t.drag(4, 3);
        expect(t.drops).toEqual([{ id: 'p', col: 4, row: 3 }]);
      });

      it('answers Enter after the arrows like the pointer', () => {
        const t = setup(map);
        t.key('ArrowLeft');
        t.key('ArrowLeft');
        t.key('ArrowLeft');
        t.key('Enter');
        expect(t.drops).toEqual([]);
        t.key('ArrowRight');
        t.key('Enter');
        expect(t.drops).toEqual([{ id: 'p', col: 3, row: 2 }]);
      });

      it('takes a big token to the sides of the window, and drops it only on squares seen', () => {
        const t = setup(map, big);
        t.send('pointerdown', 2, 2);
        t.send('pointermove', -1, 2);
        expect(Math.round(inFrame(t.el, 'left', 'width', t.token().style.left))).toBe(10);
        t.send('pointerup', -1, 2);
        t.drag(6, 3);
        expect(t.drops).toEqual([]);
        t.drag(5, 3);
        expect(t.drops).toEqual([{ id: 'p', col: 5, row: 3 }]);
      });
    });
  }
});

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CombatMap, ZoneLayer],
  template: `
    <app-combat-map
      [image]="{ url: 'map.png', width: 480, height: 360 }"
      [columns]="columns()"
      [rows]="rows()"
      [fog]="fog()"
      [combatants]="[]"
      [windowed]="true"
    >
      <app-zone-layer [columns]="columns()" [rows]="rows()" [zones]="zones" />
    </app-combat-map>
  `,
})
class WithZone {
  readonly columns = input.required<number>();
  readonly rows = input.required<number>();
  readonly fog = input.required<Vision>();
  /** A zone of one square on the side of the window's last column but one. */
  readonly zones: ZoneView[] = [
    zoneView(spellZone({ id: 'z', squares: [{ col: 7, row: 2 }] }), {
      master: false,
      combatants: [],
    }),
  ];
}

describe('a small window', () => {
  it('keeps its squares at 88 px or less', () => {
    const { el } = setup(MAPS[0]);
    const map = el.querySelector<HTMLElement>('.cm--window')!;
    expect(map.style.getPropertyValue('--cols')).toBe(String(VIEW.cols));
    expect(getComputedStyle(map).maxWidth).toBe(`${VIEW.cols * 88}px`);
  });
});

describe('the letter of a zone in a window', () => {
  it('is kept to the window, whatever the size of the map', () => {
    const letters = MAPS.map(([columns, rows]) => {
      TestBed.resetTestingModule();
      const fixture = TestBed.createComponent(WithZone);
      fixture.componentRef.setInput('columns', columns);
      fixture.componentRef.setInput('rows', rows);
      fixture.componentRef.setInput('fog', seen(columns, rows));
      fixture.detectChanges();
      const el = fixture.nativeElement as HTMLElement;
      const badge = el.querySelector<HTMLElement>('.zl__badge')!;
      const [, x] = /, (-?[\d.]+)%,/.exec(badge.style.left) ?? [];
      return Math.round(inFrame(el, 'left', 'width', x));
    });
    expect(letters[0]).toBe(letters[1]);
  });
});
