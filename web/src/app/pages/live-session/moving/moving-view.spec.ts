import { TestBed } from '@angular/core/testing';

import type { GetMapResponse } from '../../../../gen/meurpg/maps/v1/maps_pb';
import { MapMoveStop } from '../../../../gen/meurpg/maps/v1/maps_pb';
import { MapState } from '../../../core/maps/map-state';
import { mapMessage, mapToken } from '../../../core/maps/maps-testing';
import { centerOf } from '../../../core/maps/token-move';
import { FakeTokenMoveClient } from '../../../core/maps/token-move-testing';
import { TokenMover } from '../../../core/maps/token-mover';
import { MovingView } from './moving-view';

const flat = (e: Element | null | undefined) => {
  if (!e) {
    return undefined;
  }
  const copy = e.cloneNode(true) as Element;
  copy.querySelectorAll('mat-icon').forEach((i) => i.remove());
  return copy.textContent
    ?.replace(/\u00a0/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
};

describe('MovingView ("Mover Brisa" with the map, on a phone)', () => {
  async function setup(grid = { columns: 24, rows: 16 }) {
    const state = new MapState(
      async () =>
        ({
          map: mapMessage('m1', 'Estrada', {
            gridColumns: grid.columns,
            gridRows: grid.rows,
            playersMoveTokens: true,
          }),
          points: [],
          tokens: [
            mapToken('brisa', 'Brisa', { mapId: 'm1', mine: true, ...centerOf(5, 5, grid) }),
          ],
        }) as unknown as GetMapResponse,
    );
    await state.open('m1');
    const api = new FakeTokenMoveClient();
    const mover = new TokenMover(
      api,
      state,
      () => 'c1',
      () => false,
    );
    mover.pick('brisa');
    const fixture = TestBed.createComponent(MovingView);
    fixture.componentRef.setInput('mover', mover);
    fixture.componentRef.setInput('mapState', state);
    fixture.componentRef.setInput('name', 'Brisa');
    fixture.componentRef.setInput('sessionNumber', 6);
    const el = fixture.nativeElement as HTMLElement;
    const settle = async () => {
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    await settle();
    const arrow = async (name: string) => {
      el.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`)!.click();
      await settle();
    };
    const go = () => el.querySelector<HTMLButtonElement>('.go')!;
    const said = () => flat(el.querySelector('.dock__said[role="status"]'));
    return { fixture, el, api, mover, arrow, go, said, settle };
  }

  it('starts with the bar, the title focused, the map, and the button off', async () => {
    const { el, go, said, fixture } = await setup();
    expect(flat(el.querySelector('.bar__title'))).toBe('Sessão 6');
    expect(flat(el.querySelector('app-live-pill'))).toBe('Ao vivo');
    expect(flat(el.querySelector('h1'))).toBe('Mover Brisa');
    expect(document.activeElement).toBe(el.querySelector('h1'));
    expect(el.querySelector('app-map-view')).not.toBeNull();
    expect(said()).toBe(
      'Toque num quadrado do mapa Ou use as setas. Os outros ficam com o mestre.',
    );
    expect(flat(go())).toBe('Mover Brisa');
    expect(go().getAttribute('aria-disabled')).toBe('true');
    fixture.componentRef.setInput('reconnecting', true);
    fixture.detectChanges();
    expect(flat(el.querySelector('app-live-pill'))).toBe('Reconectando…');
  });

  it('an arrow chooses one square, and "Tirar a escolha" takes it back', async () => {
    const { el, arrow, go, said, settle } = await setup();
    await arrow('Um quadrado para a direita');
    expect(said()).toBe('Brisa vai 1 quadrado para a direita Distância: 1,5 m');
    expect(go().getAttribute('aria-disabled')).toBeNull();
    el.querySelector<HTMLButtonElement>('button[aria-label="Tirar a escolha"]')!.click();
    await settle();
    expect(said()).toContain('Toque num quadrado do mapa');
  });

  it('while the move is on its way the arrows and the button are off, with no X', async () => {
    const { el, arrow, go, mover, settle } = await setup();
    await arrow('Um quadrado para a direita');
    mover.busy.set(true);
    await settle();
    expect(flat(go())).toBe('Movendo Brisa…');
    expect(go().getAttribute('aria-disabled')).toBe('true');
    expect(el.querySelector('.adj__btn')!.getAttribute('aria-disabled')).toBe('true');
    expect(el.querySelector('button[aria-label="Tirar a escolha"]')).toBeNull();
  });

  const results = (stopped: MapMoveStop, moved: number) => ({
    moved: true,
    blocked: '',
    results: [
      {
        characterId: 'brisa',
        name: 'Brisa',
        ...centerOf(5 + moved, 5, { columns: 24, rows: 16 }),
        asked: 3,
        moved,
        stopped,
      },
    ],
  });

  it('says where they got, or where the move stopped, in the one status region', async () => {
    for (const [stopped, moved, notice, words] of [
      [MapMoveStop.UNSPECIFIED, 3, '.mr-notice--success', 'Brisa andou 3 (4,5 m).'],
      [MapMoveStop.WALL, 2, '.mr-notice--warning', 'O movimento parou antes.'],
      [MapMoveStop.BLOCKED, 2, '.mr-notice--warning', 'O movimento parou antes.'],
    ] as const) {
      TestBed.resetTestingModule();
      const { el, arrow, go, api, said, settle } = await setup();
      api.moveOutcome = results(stopped, moved);
      await arrow('Um quadrado para a direita');
      go().click();
      await settle();
      expect(el.querySelector(`.dock__said ${notice}`)).not.toBeNull();
      expect(said()).toContain(words);
    }
  });

  it('a refused move is an alert; the choice stays and the button is on', async () => {
    const { el, arrow, go, api, settle } = await setup();
    await arrow('Um quadrado para a direita');
    api.failWith = new Error('offline');
    go().click();
    await settle();
    expect(el.querySelector('[role="alert"].mr-notice--danger')).not.toBeNull();
    expect(go().getAttribute('aria-disabled')).toBeNull();
  });

  it('on a map with no grid there are no arrows and no button', async () => {
    const { el, said } = await setup({ columns: 0, rows: 0 });
    expect(said()).toBe('Este mapa não tem grade: peça ao mestre para mover Brisa.');
    expect(el.querySelector('app-move-adjust')).toBeNull();
    expect(el.querySelector('.go')).toBeNull();
  });

  it('"Voltar à sessão" asks the page to close it', async () => {
    const { el, fixture } = await setup();
    const back = vi.fn();
    fixture.componentInstance.back.subscribe(back);
    el.querySelector<HTMLButtonElement>('button[aria-label="Voltar à sessão"]')!.click();
    expect(back).toHaveBeenCalled();
  });
});
