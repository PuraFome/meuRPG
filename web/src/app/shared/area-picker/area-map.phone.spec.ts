import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import {
  AreaPlacement,
  CombatantKind,
  PreviewSpellAreaResponseSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { SpellAreaShape } from '../../../gen/meurpg/rules/v1/rules_pb';
import type { AreaPick } from '../../core/combat/area-flow';
import { combatant } from '../../core/combat/combat-testing';
import type { Vision } from '../../core/maps/vision';
import { AreaMap } from './area-map';

/** The width of the map's box on the phone, and the height of its window. */
const WIDTH = 354;
const HEIGHT = 320;
/** Each square is 20 px for the pointer (the picker's layer is stubbed at 20 px a square). */
const SQ = 20;

const plain = (t: string | null | undefined) =>
  (t ?? '').replace(/ /g, ' ').replace(/\s+/g, ' ').trim();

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

function stubPhone(matches: boolean) {
  vi.stubGlobal('matchMedia', () => ({
    matches,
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
  over: { phone?: boolean; columns?: number; rows?: number; master?: boolean; fog?: Vision } = {},
) {
  stubPhone(over.phone ?? true);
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
    await t.pointer('pointerup', 22, 15, 'touch', 30);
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
      expect(line(t.el)[1]).toBeCloseTo(((col + 0.5) / 60) * 100, 3);
    }
  });

  it('is drawn as ever with a mouse', async () => {
    const t = await setup({ phone: false });
    await t.pointer('pointerup', 22, 14, 'mouse');
    expect(t.el.querySelector('.am__frame')).toBeNull();
    expect(line(t.el)[0]).toBeCloseTo((20.5 / 60) * 100, 3);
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

  it('lets a player on a map with fog step past it, and draws the answer from there', async () => {
    const t = await atEdge({ fog });
    expect(t.places.at(-1)).toEqual({ kind: 'point', square: { col: 8, row: 2 } });
    t.ref.setInput(
      'preview',
      create(PreviewSpellAreaResponseSchema, { origin: { col: 8, row: 2 } }),
    );
    await t.fixture.whenStable();
    expect(t.el.querySelector<HTMLElement>('.am__diamond')!.style.left).toBe('106.25%');
  });

  it('keeps the master on the map', async () => {
    const t = await atEdge({ fog, master: true });
    // the same square again confirms, and places nothing new
    expect(t.places).toEqual([]);
  });
});
