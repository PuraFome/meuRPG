import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';

import { CombatantKind } from '../../../gen/meurpg/play/v1/combat_pb';
import type { Square } from '../../core/combat/combat-grid';
import { combatant } from '../../core/combat/combat-testing';
import type { Vision } from '../../core/maps/vision';
import { centred, squareSide, stubScreen } from '../../../test-phone';
import { CombatMap } from '../combat-map/combat-map';
import { TeleportMap } from './teleport-map';

const caster = combatant({
  id: 'p',
  label: 'Pensantus',
  kind: CombatantKind.PLAYER,
  mine: true,
  col: 4,
  row: 4,
});
const goblin = combatant({ id: 'g1', label: 'Goblin 1', col: 5, row: 4 });

const plain = (t: string | null | undefined) =>
  (t ?? '')
    .replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

/** The same part seen on any map: 8 columns and 6 rows, from `at`. */
function seen(columns: number, rows: number, at: Square = { col: 0, row: 0 }): Vision {
  const states = new Uint8Array(columns * rows);
  for (let row = at.row; row < at.row + 6; row++) {
    states.fill(3, row * columns + at.col, row * columns + at.col + 8);
  }
  return { columns, rows, states, fogEnabled: true, tiles: [] } as unknown as Vision;
}

async function setup(
  over: {
    phone?: boolean;
    columns?: number;
    rows?: number;
    fog?: Vision;
    master?: boolean;
    /** How far everyone stands from where they are on the first map. */
    at?: Square;
  } = {},
) {
  stubScreen(over.phone ?? true);
  const columns = over.columns ?? 60;
  const fixture = TestBed.createComponent(TeleportMap);
  const ref = fixture.componentRef;
  ref.setInput('image', { url: 'map.png', width: 1200, height: 800 });
  ref.setInput('columns', columns);
  ref.setInput('rows', over.rows ?? 40);
  const at = over.at ?? { col: 0, row: 0 };
  ref.setInput(
    'combatants',
    [caster, goblin].map((c) => ({ ...c, col: c.col + at.col, row: c.row + at.row })),
  );
  ref.setInput('master', over.master ?? false);
  ref.setInput('casterId', 'p');
  ref.setInput('reachFt', 30);
  ref.setInput('fog', over.fog ?? null);
  const picks: (Square | null)[] = [];
  fixture.componentInstance.pick.subscribe((p) => {
    picks.push(p);
    ref.setInput('picked', p);
  });
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const choose = async (col: number, row: number) => {
    fixture.debugElement.query(By.directive(CombatMap)).triggerEventHandler('choose', { col, row });
    await fixture.whenStable();
  };
  const press = async (name: string) => {
    el.querySelector<HTMLButtonElement>(`[aria-label="${name}"]`)!.click();
    await fixture.whenStable();
  };
  const alert = () => plain(el.querySelector('[role="alert"] p')?.textContent);
  const line = () => plain(fixture.componentInstance.line());
  const live = () => plain(el.querySelector('[role="status"]')?.textContent);
  return { fixture, el, picks, choose, press, alert, line, live };
}

describe('TeleportMap on a phone', () => {
  it('opens with squares of 44 px, centred on the caster, with the words of a finger', async () => {
    const t = await setup();
    expect(squareSide(t.el, 60)).toBe(44);
    const box = t.el.querySelector<HTMLElement>('.scroller')!;
    expect([box.scrollLeft, box.scrollTop]).toEqual(centred(4, 4, 44));
    const hint = t.el.querySelector('.hint')!;
    expect(plain(hint.firstChild?.textContent)).toBe(
      'Toque para escolher o espaço para onde você vai, até 9 m, num lugar que você vê; arraste para mover o mapa.',
    );
    expect(hint.querySelector('.mr-visually-hidden')!.textContent).toContain('As setas');
  });

  it('answers a tap on a token with the occupied sentence, and picks nothing', async () => {
    const t = await setup();
    t.el.querySelector('[data-id="g1"]')!.dispatchEvent(
      new MouseEvent('click', {
        bubbles: true,
        // 354 x 320 for 60 x 40 squares: the middle of column 5, row 4
        clientX: 5.5 * (354 / 60),
        clientY: 4.5 * (320 / 40),
      }),
    );
    await t.fixture.whenStable();
    expect(t.picks).toEqual([null]);
    // a phone says it in the line over the buttons, and not a second time under the map
    expect(t.line()).toBe('Esse espaço não está disponível');
    expect(t.el.querySelector('[role="alert"]')).toBeNull();
  });

  it('answers a square past the edge as any square not seen, on a map of either size', async () => {
    const tap = async (columns: number, rows: number) => {
      const t = await setup({ columns, rows, fog: seen(columns, rows) });
      // column 8 is past the small map's edge, and not seen on the large one
      await t.choose(8, 4);
      const said = [t.picks, t.line(), t.live()];
      TestBed.resetTestingModule();
      return said;
    };
    const small = await tap(8, 6);
    expect(small).toEqual(await tap(20, 12));
    expect(small[0]).toEqual([null]);
    expect(small[1]).toBe('Esse espaço não está disponível');
  });

  it('answers a square past the west edge as any square not seen, on a map of either size', async () => {
    const tap = async (columns: number, rows: number) => {
      const t = await setup({ columns, rows, fog: seen(columns, rows) });
      await t.choose(-1, 4);
      const said = [t.picks, t.line(), t.live()];
      TestBed.resetTestingModule();
      return said;
    };
    const small = await tap(8, 6);
    expect(small).toEqual(await tap(20, 12));
    expect(small[0]).toEqual([null]);
    expect(small[1]).toBe('Esse espaço não está disponível');
  });

  it('counts the name of a square from the window', async () => {
    const names = async (columns: number, rows: number, at: Square) => {
      const t = await setup({ columns, rows, at, fog: seen(columns, rows, at) });
      const said: string[] = [];
      for (const [col, row] of [
        [-2, -2],
        [-1, 4],
        [6, 4],
        [9, 7],
      ]) {
        await t.choose(at.col + col, at.row + row);
        said.push(t.live());
      }
      await t.press('Afastar o mapa');
      await t.press('Um quadrado para a esquerda');
      said.push(t.live());
      TestBed.resetTestingModule();
      return said;
    };
    const corner = await names(8, 6, { col: 0, row: 0 });
    expect(await names(40, 30, { col: 17, row: 12 })).toEqual(corner);
    expect(corner[0]).toMatch(/^Coluna 1, linha 1, /);
    expect(corner[2]).toMatch(/^Coluna 9, linha 7, .*Escolhido\.$/);
  });

  it('counts the name of a square from the grid for the master', async () => {
    const at = { col: 17, row: 12 };
    const t = await setup({ columns: 40, rows: 30, at, fog: seen(40, 30, at), master: true });
    await t.choose(23, 16);
    expect(t.live()).toMatch(/^Coluna 24, linha 17, /);
  });

  it('brings a square the arrows or the nudge moved out of the window back into it', async () => {
    const t = await setup();
    const box = t.el.querySelector<HTMLElement>('.scroller')!;
    await t.choose(30, 20);
    box.scrollLeft = 0;
    const group = t.el.querySelector('[role="group"][tabindex="0"]')!;
    group.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
    await t.fixture.whenStable();
    expect(box.scrollLeft).toBeGreaterThan(0);
    await t.press('Afastar o mapa');
    box.scrollLeft = 0;
    await t.press('Um quadrado para a direita');
    expect(box.scrollLeft).toBeGreaterThan(0);
  });

  it('says nothing of dragging where the whole map already fits', async () => {
    const t = await setup({ columns: 8, rows: 6 });
    expect(plain(t.el.querySelector('.hint')!.firstChild?.textContent)).not.toContain('arraste');
  });

  it('offers "Ajustar o ponto" under 44 px', async () => {
    const t = await setup();
    await t.choose(6, 4);
    expect(t.el.querySelector('.nudge')).toBeNull();
    await t.press('Afastar o mapa');
    await t.press('Um quadrado para a direita');
    expect(t.picks.at(-1)).toEqual({ col: 7, row: 4 });
  });
});

describe('TeleportMap with a mouse', () => {
  it('shows the whole map, with no zoom, and the words of the keys', async () => {
    const t = await setup({ phone: false });
    expect(squareSide(t.el, 60)).toBeNull();
    expect(t.el.querySelector('[aria-label="Afastar o mapa"]')).toBeNull();
    const hint = t.el.querySelector('.hint')!;
    expect(hint.querySelector('.mr-visually-hidden')).toBeNull();
    expect(plain(hint.textContent)).toContain('As setas movem o quadrado a partir de você.');
  });

  it('leaves a click on a token as nothing', async () => {
    const t = await setup({ phone: false });
    t.el.querySelector('[data-id="g1"]')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await t.fixture.whenStable();
    expect(t.picks).toEqual([]);
  });
});
