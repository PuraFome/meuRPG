import { ApplicationRef, ElementRef, Injector, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import type { GetMapResponse } from '../../../../gen/meurpg/maps/v1/maps_pb';
import { MapState } from '../../../core/maps/map-state';
import { mapMessage, mapToken } from '../../../core/maps/maps-testing';
import { centerOf } from '../../../core/maps/token-move';
import { FakeTokenMoveClient } from '../../../core/maps/token-move-testing';
import { TokenMover } from '../../../core/maps/token-mover';
import { Moving } from './moving';

const GRID = { columns: 24, rows: 16 };

describe('Moving (the view of "Mover <nome>" on a phone)', () => {
  async function setup() {
    let playersMove = true;
    let tokens = [mapToken('brisa', 'Brisa', { mapId: 'm1', mine: true, ...centerOf(5, 5, GRID) })];
    const state = new MapState(
      async () =>
        ({
          map: mapMessage('m1', 'Estrada', {
            gridColumns: 24,
            gridRows: 16,
            playersMoveTokens: playersMove,
          }),
          points: [],
          tokens,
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
    const inputs = {
      phone: signal(true),
      live: signal(true),
      combatOnScreen: signal(false),
      currentMapId: signal<string | null>('m1'),
      shownImage: signal<{ id: string } | null>(null),
    };
    const injector = TestBed.inject(Injector);
    const moving = TestBed.runInInjectionContext(
      () =>
        new Moving(
          { ...inputs, mapState: state, mover },
          new ElementRef(document.createElement('div')),
          injector,
        ),
    );
    const tick = () => TestBed.inject(ApplicationRef).tick();
    const start = () => {
      mover.pick('brisa');
      moving.start();
      tick();
    };
    const change = async (patch: { playersMove?: boolean; tokens?: [] }) => {
      playersMove = patch.playersMove ?? playersMove;
      tokens = patch.tokens ?? tokens;
      await state.refresh();
      tick();
    };
    return { moving, mover, inputs, api, tick, start, change };
  }

  it('opens on the token it moves', async () => {
    const { moving, start } = await setup();
    start();
    expect(moving.open()).toBe(true);
    expect(moving.spot()).toEqual(centerOf(5, 5, GRID));
  });

  it('"Voltar à sessão" closes it and drops the choice', async () => {
    const { moving, mover, start } = await setup();
    start();
    mover.tap(centerOf(8, 5, GRID));
    moving.back();
    expect(moving.open()).toBe(false);
    expect(mover.selected()).toEqual([]);
    expect(mover.target()).toBeNull();
  });

  const reasons: [string, (p: Awaited<ReturnType<typeof setup>>) => unknown][] = [
    ['a fight comes on screen', (p) => p.inputs.combatOnScreen.set(true)],
    ["the session's map changes", (p) => p.inputs.currentMapId.set('m2')],
    ['the session ends', (p) => p.inputs.live.set(false)],
    ['the token leaves the map', (p) => p.change({ tokens: [] })],
    ["the master's switch is taken back", (p) => p.change({ playersMove: false })],
  ];
  for (const [what, happens] of reasons) {
    it(`closes for good, the choice dropped, when ${what}`, async () => {
      const page = await setup();
      page.start();
      page.mover.tap(centerOf(8, 5, GRID));
      await happens(page);
      page.tick();
      expect(page.moving.open()).toBe(false);
      expect(page.mover.selected()).toEqual([]);
      expect(page.mover.target()).toBeNull();
      expect(page.api.calls).toEqual([]);
    });
  }

  it('keeps the choice when the screen grows past a phone', async () => {
    const { moving, mover, inputs, tick, start } = await setup();
    start();
    mover.tap(centerOf(8, 5, GRID));
    inputs.phone.set(false);
    tick();
    expect(moving.open()).toBe(false);
    expect(mover.selected()).toEqual(['brisa']);
    expect(mover.target()).toEqual(centerOf(8, 5, GRID));
  });

  it('a move on its way when it closes is said by the card', async () => {
    const { mover, inputs, tick, start } = await setup();
    start();
    mover.tap(centerOf(8, 5, GRID));
    const going = mover.move();
    inputs.combatOnScreen.set(true);
    tick();
    await going;
    expect(mover.late()).toBe(true);
    expect(mover.last()).not.toBeNull();
  });

  it('has a row for an image shown after it opened, until it is seen or stopped', async () => {
    const { moving, inputs, tick, start } = await setup();
    inputs.shownImage.set({ id: 'old' });
    start();
    expect(moving.imageNews()).toBe(false);
    inputs.shownImage.set({ id: 'new' });
    tick();
    expect(moving.imageNews()).toBe(true);
    moving.imageSeen();
    expect(moving.imageNews()).toBe(false);
    inputs.shownImage.set(null);
    tick();
    inputs.shownImage.set({ id: 'new' });
    tick();
    expect(moving.imageNews()).toBe(true);
    inputs.shownImage.set(null);
    tick();
    expect(moving.imageNews()).toBe(false);
  });
});
