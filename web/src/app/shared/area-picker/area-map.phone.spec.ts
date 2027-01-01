import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import {
  AreaPlacement,
  CombatantKind,
  PreviewSpellAreaResponseSchema,
  TargetInReachSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { SpellAreaShape } from '../../../gen/meurpg/rules/v1/rules_pb';
import type { AreaPick } from '../../core/combat/area-flow';
import { combatant } from '../../core/combat/combat-testing';
import type { Vision } from '../../core/maps/vision';
import { newWall } from '../../core/combat/spell-wall';
import { AreaAnnouncer } from './area-announcer';
import { AreaMap } from './area-map';

/** The width of the map's box on the phone, and the height of its window. */
const WIDTH = 354;
const HEIGHT = 320;
/** Each square is 20 px for the pointer (the picker's layer is stubbed at 20 px a square). */
const SQ = 20;

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const caster = combatant({
  id: 'p',
  label: 'Pensantus',
  kind: CombatantKind.PLAYER,
  mine: true,
  col: 20,
  row: 14,
});
const goblin = combatant({ id: 'g1', label: 'Goblin 1', col: 22, row: 14 });
const unseen = combatant({ id: 'g2', label: 'Goblin 2', col: 23, row: 14, hidden: true });

function stubPhone(phone: boolean, coarse: boolean) {
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('max-width') ? phone : coarse,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = () => undefined;
      disconnect = () => undefined;
    },
  );
  vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(WIDTH);
  vi.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(HEIGHT);
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue({
    left: 0,
    top: 0,
    width: WIDTH,
    height: HEIGHT,
  } as DOMRect);
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

async function setup(
  over: {
    phone?: boolean;
    coarse?: boolean;
    columns?: number;
    rows?: number;
    master?: boolean;
    fog?: Vision;
    wall?: boolean;
  } = {},
) {
  stubPhone(over.phone ?? true, over.coarse ?? over.phone ?? true);
  const columns = over.columns ?? 60;
  const rows = over.rows ?? 40;
  const fixture = TestBed.createComponent(AreaMap);
  const ref = fixture.componentRef;
  ref.setInput('image', { url: 'map.png', width: 1200, height: 800 });
  ref.setInput('columns', columns);
  ref.setInput('rows', rows);
  ref.setInput('combatants', [caster, goblin, unseen]);
  ref.setInput('casterId', 'p');
  ref.setInput('spell', 'Bola de Fogo');
  ref.setInput('placement', AreaPlacement.POINT);
  ref.setInput('area', { shape: SpellAreaShape.SPHERE, sizeFt: 20, widthFt: 0 });
  ref.setInput('rangeFt', 150);
  ref.setInput('master', over.master ?? false);
  ref.setInput('fog', over.fog ?? null);
  ref.setInput('wall', over.wall ? newWall(false) : null);
  const places: (AreaPick | null)[] = [];
  fixture.componentInstance.place.subscribe((p) => {
    places.push(p);
    ref.setInput('placed', p);
  });
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const app = el.querySelector<HTMLElement>('[role="application"]')!;
  app.getBoundingClientRect = () =>
    ({ left: 0, top: 0, width: columns * SQ, height: rows * SQ }) as DOMRect;
  const pointer = async (type: string, col: number, row: number, kind = 'touch', dx = 0) => {
    const ev = new MouseEvent(type, {
      bubbles: true,
      clientX: col * SQ + SQ / 2 + dx,
      clientY: row * SQ + SQ / 2,
      button: 0,
    });
    Object.defineProperty(ev, 'pointerType', { value: kind });
    Object.defineProperty(ev, 'pointerId', { value: 7 });
    app.dispatchEvent(ev);
    await fixture.whenStable();
  };
  const tap = async (col: number, row: number) => {
    await pointer('pointerdown', col, row);
    await pointer('pointerup', col, row);
    await pointer('click', col, row);
  };
  const button = (name: string) => el.querySelector<HTMLButtonElement>(`[aria-label="${name}"]`);
  const press = async (name: string) => {
    button(name)!.click();
    await fixture.whenStable();
  };
  /** The side of a square as drawn, in px; `null` while the whole map is fitted. */
  const side = () => {
    const width = el.querySelector<HTMLElement>('.cm')!.style.width;
    return width ? parseFloat(width) / columns : null;
  };
  const scroller = () => el.querySelector<HTMLElement>('.scroller')!;
  return { fixture, ref, el, places, pointer, tap, press, button, side, scroller };
}

/** The scroll that puts the middle of a square in the middle of the window. */
const centred = (col: number, row: number, side: number) => [
  (col + 0.5) * side - WIDTH / 2,
  (row + 0.5) * side - HEIGHT / 2,
];
const scroll = (el: HTMLElement) => [el.scrollLeft, el.scrollTop];

describe('AreaMap on a phone: the window', () => {
  it('opens with squares of 44 px, centred on the caster, with "+" off', async () => {
    const t = await setup();
    expect(t.side()).toBe(44);
    expect(scroll(t.scroller())).toEqual(centred(20, 14, 44));
    expect(t.button('Aproximar o mapa')!.getAttribute('aria-disabled')).toBe('true');
    expect(t.button('Afastar o mapa')!.getAttribute('aria-disabled')).toBeNull();
  });

  it('steps 44, 30, 22 and the whole map, keeping the caster and then the chosen point in view', async () => {
    const t = await setup();
    await t.press('Afastar o mapa');
    expect(t.side()).toBe(30);
    expect(scroll(t.scroller())).toEqual(centred(20, 14, 30));
    await t.tap(25, 16);
    // a tap moves nothing
    expect(scroll(t.scroller())).toEqual(centred(20, 14, 30));
    await t.press('Afastar o mapa');
    expect(t.side()).toBe(22);
    expect(scroll(t.scroller())).toEqual(centred(25, 16, 22));
    await t.press('Afastar o mapa');
    expect(t.side()).toBeNull();
  });

  it('goes by the size of a square: a step smaller than the whole map is left out', async () => {
    // 12 columns are 29.5 px each on this phone: 44 and 30 are larger, 22 is not.
    const t = await setup({ columns: 12, rows: 8 });
    expect(t.side()).toBe(44);
    await t.press('Afastar o mapa');
    expect(t.side()).toBe(30);
    await t.press('Afastar o mapa');
    expect(t.side()).toBeNull();
    expect(t.button('Afastar o mapa')!.getAttribute('aria-disabled')).toBe('true');
  });

  it('offers no zoom when the whole map has squares of 44 px or more', async () => {
    const t = await setup({ columns: 8, rows: 6 });
    expect(t.side()).toBeNull();
    expect(t.button('Aproximar o mapa')).toBeNull();
    await t.tap(2, 2);
    expect(t.el.querySelector('.nudge')).toBeNull();
  });

  it('puts the zoom buttons under the map, with the legend', async () => {
    const t = await setup();
    const zoom = t.button('Afastar o mapa')!;
    expect(zoom.closest('.zoomable')).toBeNull();
    expect(zoom.closest('.below')!.querySelector('.mr-legend')).not.toBeNull();
  });

  it('offers "Ajustar o ponto" only when the squares are under 44 px', async () => {
    const t = await setup();
    await t.tap(22, 15);
    expect(t.el.querySelector('.nudge')).toBeNull();
    await t.press('Afastar o mapa');
    expect(t.el.querySelector('.nudge')).not.toBeNull();
  });

  it('chooses with a still finger, not with one that moved, and draws no lifted template', async () => {
    const t = await setup();
    await t.pointer('pointerdown', 22, 15);
    expect(t.el.querySelector('.am__edge')?.getAttribute('d')).toBe('');
    await t.pointer('pointermove', 22, 15, 'touch', 30);
    await t.pointer('pointercancel', 22, 15, 'touch', 30);
    await t.pointer('pointerdown', 22, 15);
    await t.pointer('pointerup', 22, 15);
    // no click of the browser, no pick
    expect(t.places).toEqual([]);
    await t.tap(22, 15);
    expect(t.places).toEqual([{ kind: 'point', square: { col: 22, row: 15 } }]);
  });

  it('says the two gestures before anything is picked', async () => {
    const t = await setup();
    expect(plain(t.el.querySelector('.hint')?.textContent)).toBe(
      'Toque para escolher o ponto; arraste para mover o mapa. A esfera tem 6 m de raio (4 quadrados).',
    );
  });

  it('tells a tap outside the range under the map', async () => {
    const t = await setup();
    await t.tap(59, 39);
    const alert = t.el.querySelector('[role="alert"]')!;
    const map = t.el.querySelector('app-combat-map')!;
    expect(map.compareDocumentPosition(alert) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});

describe('AreaMap on a phone: a square with a creature', () => {
  const line = (el: HTMLElement) =>
    ['x1', 'x2'].map((a) => Number(el.querySelector('.am__measure')!.getAttribute(a)));
  const diamond = (el: HTMLElement) => el.querySelector<HTMLElement>('.am__diamond')!.style.left;

  it('frames the square, puts the diamond in its corner and stops the line at both sides', async () => {
    const t = await setup();
    await t.tap(22, 14);
    expect(t.el.querySelector('.am__frame')).not.toBeNull();
    expect(parseFloat(diamond(t.el))).toBeCloseTo((22.9 / 60) * 100, 3);
    // from the caster's right side (column 21) to the goblin's left side (column 22)
    const [x1, x2] = line(t.el);
    expect(x1).toBeCloseTo((21 / 60) * 100, 3);
    expect(x2).toBeCloseTo((22 / 60) * 100, 3);
  });

  it('is drawn the same on an empty square and under a creature the player does not see', async () => {
    const t = await setup();
    for (const col of [23, 24]) {
      await t.tap(col, 14);
      expect(t.el.querySelector('.am__frame')).toBeNull();
      expect(parseFloat(diamond(t.el))).toBeCloseTo(((col + 0.5) / 60) * 100, 3);
      expect(line(t.el)[1]).toBeCloseTo((col / 60) * 100, 3);
    }
  });

  it('is drawn as ever with a mouse', async () => {
    const t = await setup({ phone: false });
    await t.pointer('pointerup', 22, 14, 'mouse');
    expect(t.el.querySelector('.am__frame')).toBeNull();
    expect(line(t.el)[0]).toBeCloseTo((20.5 / 60) * 100, 3);
  });
});

describe('AreaMap on a phone: the length of the line', () => {
  const top = (el: HTMLElement) =>
    parseFloat(el.querySelector<HTMLElement>('.am__length')!.style.top);

  it('sits on the line, and a square above both tokens when they are less than 3 squares apart', async () => {
    const t = await setup();
    await t.tap(23, 14);
    expect(top(t.el)).toBeCloseTo((14.5 / 40) * 100, 3);
    await t.tap(22, 14);
    expect(top(t.el)).toBeCloseTo((13.5 / 40) * 100, 3);
    await t.tap(21, 15);
    expect(top(t.el)).toBeCloseTo((13.5 / 40) * 100, 3);
  });

  it('goes below them when there is no row above', async () => {
    const t = await setup();
    t.ref.setInput('combatants', [{ ...caster, row: 0 }]);
    await t.tap(21, 1);
    expect(top(t.el)).toBeCloseTo((2.5 / 40) * 100, 3);
  });

  it('stays on the line with a mouse', async () => {
    const t = await setup({ phone: false });
    await t.pointer('pointerup', 22, 14, 'mouse');
    expect(top(t.el)).toBeCloseTo((14.5 / 40) * 100, 3);
  });
});

describe('AreaMap: the point stays in the window', () => {
  it('follows "Ajustar o ponto" and the arrows when they leave it, and never a tap', async () => {
    const t = await setup();
    await t.press('Afastar o mapa');
    const opened = scroll(t.scroller());
    await t.tap(24, 14);
    await t.press('Um quadrado para a direita');
    // column 25 is inside the window
    expect(scroll(t.scroller())).toEqual(opened);
    await t.tap(40, 14);
    expect(scroll(t.scroller())).toEqual(opened);
    await t.press('Um quadrado para a direita');
    expect(scroll(t.scroller())).toEqual(centred(41, 14, 30));
    const app = t.el.querySelector('[role="application"]')!;
    for (let i = 0; i < 4; i++) {
      app.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'ArrowDown', shiftKey: true, bubbles: true }),
      );
    }
    await t.fixture.whenStable();
    expect(t.scroller().scrollTop).not.toBe(centred(41, 14, 30)[1]);
  });

  it('brings the square picked in "Centrar em…" into it', async () => {
    const t = await setup();
    t.ref.setInput('seen', [
      create(TargetInReachSchema, { combatantId: 'g1', label: 'Goblin 1', distanceFt: 10 }),
    ]);
    t.scroller().scrollLeft = 0;
    await t.fixture.whenStable();
    t.el.querySelector<HTMLButtonElement>('.center__btn')!.click();
    await t.fixture.whenStable();
    t.el.querySelector<HTMLElement>('.center__opt')!.click();
    await t.fixture.whenStable();
    expect(scroll(t.scroller())).toEqual(centred(22, 14, 44));
  });
});

describe('AreaMap: the words follow the finger', () => {
  const hint = (el: HTMLElement) => plain(el.querySelector('.hint')?.textContent);

  it('says "arraste" for no pick on a wide screen with a coarse pointer', async () => {
    const t = await setup({ phone: false, coarse: true });
    expect(hint(t.el)).toContain('Toque para escolher o ponto');
    const wall = await setup({ phone: false, coarse: true, wall: true });
    expect(hint(wall.el)).not.toContain('rraste');
  });

  it('says nothing of dragging where the map has no zoom', async () => {
    for (const phone of [true, false]) {
      const t = await setup({ phone, coarse: true, columns: 8, rows: 6 });
      expect(hint(t.el)).toContain('Toque para escolher o ponto.');
      expect(hint(t.el)).not.toContain('rraste');
      TestBed.resetTestingModule();
    }
  });

  it('keeps the words of a mouse where the pointer is fine', async () => {
    const t = await setup({ phone: false });
    expect(hint(t.el)).toContain('Toque no mapa ou arraste');
  });
});

describe('AreaMap: the count is said once', () => {
  const answered = async (phone: boolean) => {
    const t = await setup({ phone });
    const said = vi.spyOn(AreaAnnouncer.prototype, 'say');
    if (phone) {
      await t.tap(22, 14);
    } else {
      await t.pointer('pointerup', 22, 14, 'mouse');
    }
    t.ref.setInput(
      'preview',
      create(PreviewSpellAreaResponseSchema, {
        origin: { col: 22, row: 14 },
        targets: [{ combatantId: 'g1' }],
      }),
    );
    await t.fixture.whenStable();
    return said.mock.calls.map(([text]) => plain(text)).join(' | ');
  };

  it('leaves the count to the line over the buttons on a phone, and says it on a wider screen', async () => {
    expect(await answered(true)).not.toContain('criatura');
    expect(await answered(false)).toContain('1 criatura na área');
  });
});

describe('AreaMap: a refusal of a tap', () => {
  it('stands over the map on a wider screen', async () => {
    const t = await setup({ phone: false });
    await t.pointer('pointerup', 59, 39, 'mouse');
    const alert = t.el.querySelector('[role="alert"]')!;
    const map = t.el.querySelector('app-combat-map')!;
    expect(map.compareDocumentPosition(alert) & Node.DOCUMENT_POSITION_PRECEDING).toBeTruthy();
  });
});

describe('AreaMap: a point past the edge', () => {
  const fog: Vision = {
    columns: 8,
    rows: 6,
    states: new Uint8Array(48).fill(1),
    revision: 1,
    characterOnMap: true,
    fogEnabled: true,
    groupVision: false,
    tilesPath: '',
    tileSquares: 0,
    tiles: [],
  };
  const right = 'Um quadrado para a direita';

  async function atEdge(over: Parameters<typeof setup>[0]) {
    const t = await setup({ phone: false, columns: 8, rows: 6, ...over });
    t.ref.setInput('placed', { kind: 'point', square: { col: 7, row: 2 } });
    await t.fixture.whenStable();
    await t.press(right);
    return t;
  }

  it('lets a player on a map with fog step past it', async () => {
    const t = await atEdge({ fog });
    expect(t.places.at(-1)).toEqual({ kind: 'point', square: { col: 8, row: 2 } });
  });

  it('keeps the master on the map', async () => {
    const t = await atEdge({ fog, master: true });
    // the same square again confirms, and places nothing new
    expect(t.places).toEqual([]);
  });
});
