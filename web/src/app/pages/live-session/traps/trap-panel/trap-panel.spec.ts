import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MatBottomSheet } from '@angular/material/bottom-sheet';
import { MatDialog } from '@angular/material/dialog';
import { of } from 'rxjs';
import { create } from '@bufbuild/protobuf';

import { MapPointKind, MapPointSchema, TrapState } from '../../../../../gen/meurpg/maps/v1/maps_pb';
import { PendingDamageStatus } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { TrapDamageSchema } from '../../../../../gen/meurpg/play/v1/traps_pb';
import { CastingClient } from '../../../../core/casting/casting-client';
import { MapsClient } from '../../../../core/maps/maps-client';
import { MapState } from '../../../../core/maps/map-state';
import { TrapBoard } from '../../../../core/traps/trap-board';
import { CombatClient } from '../../../../core/combat/combat-client';
import { TrapsClient } from '../../../../core/traps/traps-client';
import { TrapPanel } from './trap-panel';

const trap = (id: string, name: string, state: TrapState) =>
  create(MapPointSchema, {
    id,
    kind: MapPointKind.TRAP,
    name,
    trap: { state, noticeDc: 15, findDc: 15, areaSize: 1 },
  });

describe('TrapPanel', () => {
  function setup(
    points: ReturnType<typeof trap>[],
    answer: { revealed?: ReturnType<typeof trap>; refuseDisarm?: boolean } = {},
  ) {
    const disarmed: string[] = [];
    const maps = {
      getTrapNoticers: async () => ({ noticeDc: 15, noticers: [] }),
      disarmTrap: async (_c: string, _m: string, id: string) => {
        if (answer.refuseDisarm) {
          throw new Error('refused');
        }
        disarmed.push(id);
        return trap(id, 'Fosso escondido', TrapState.DISARMED);
      },
    };
    let waiting: readonly unknown[] = [];
    const traps = {
      activity: async () => ({ activity: [] }),
      damages: async () => ({ damages: waiting }),
      applyDamage: async () => {
        waiting = [];
        return { concentrationDc: 10, concentrationCastId: 'cast-1' };
      },
    };
    const sheet = { open: () => ({ afterClosed: () => of(answer.revealed) }) };
    TestBed.configureTestingModule({
      providers: [
        { provide: MapsClient, useValue: maps },
        { provide: TrapsClient, useValue: traps },
        { provide: CombatClient, useValue: {} },
        { provide: CastingClient, useValue: { list: async () => ({ active: [] }) } },
        { provide: MatDialog, useValue: sheet },
        { provide: MatBottomSheet, useValue: sheet },
      ],
    });
    const state = new MapState(async () => ({}) as never);
    state.map.set({ id: 'm' } as never);
    state.points.set(points);
    const board = new TrapBoard(
      traps as never,
      maps as never,
      () => 'c',
      () => 'm',
      () => true,
    );
    const fixture = TestBed.createComponent(TrapPanel);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('state', state);
    fixture.componentRef.setInput('board', board);
    fixture.detectChanges();
    const wait = async (damage: unknown) => {
      waiting = [damage];
      await board.refresh();
    };
    return {
      fixture,
      el: fixture.nativeElement as HTMLElement,
      disarmed,
      state,
      signal,
      answer,
      board,
      wait,
    };
  }

  it('draws nothing while the map has no trap and no damage waits', () => {
    expect(setup([]).el.querySelector('section')).toBeNull();
  });

  it('opens the first armed card and counts the armed ones', async () => {
    const { fixture, el } = setup([
      trap('a', 'Antiga', TrapState.DISARMED),
      trap('b', 'Fosso escondido', TrapState.ARMED),
      trap('c', 'Agulha', TrapState.ARMED),
    ]);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.textContent).toContain('2 armadas');
    const open = Array.from(el.querySelectorAll('app-trap-card')).filter((c) =>
      c.textContent?.includes('Esconder detalhes'),
    );
    expect(open).toHaveLength(1);
    expect(open[0].textContent).toContain('Fosso escondido');
  });

  it('disarms through the server and shows the point as it came back', async () => {
    const { fixture, el, disarmed, state } = setup([trap('b', 'Fosso escondido', TrapState.ARMED)]);
    await fixture.whenStable();
    fixture.detectChanges();
    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent?.includes('Desarmar'))!
      .click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(disarmed).toEqual(['b']);
    expect(state.points()[0].trap?.state).toBe(TrapState.DISARMED);
    expect(el.textContent).toContain('Desarmada');
  });

  it("drops the failed disarm's alert once a later action on a trap works", async () => {
    const { fixture, el, answer } = setup([trap('b', 'Fosso escondido', TrapState.ARMED)], {
      refuseDisarm: true,
    });
    await fixture.whenStable();
    fixture.detectChanges();
    const button = (text: string) =>
      Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes(text))!;
    button('Desarmar').click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')).not.toBeNull();
    answer.revealed = trap('b', 'Fosso escondido', TrapState.ARMED);
    button('Revelar para').click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });

  it('says in plain sight when a trap fired and caught nobody (R4)', async () => {
    const { fixture, el, answer } = setup([trap('b', 'Dardos envenenados', TrapState.ARMED)]);
    await fixture.whenStable();
    fixture.detectChanges();
    answer.revealed = { caught: [] } as never;
    Array.from(el.querySelectorAll('button'))
      .find((b) => b.textContent?.includes('Disparar…'))!
      .click();
    await fixture.whenStable();
    fixture.detectChanges();
    const notice = el.querySelector('.mr-notice[role="status"]');
    expect(notice?.textContent).toContain('ninguém estava na área');
    expect(notice?.textContent).toContain('Dardos envenenados');
  });

  describe('the concentration line of a damage applied (#1627)', () => {
    const damage = create(TrapDamageSchema, {
      id: 'd1',
      characterName: 'Toren',
      status: PendingDamageStatus.ROLLED,
      amount: 7,
    });

    async function applied(points: ReturnType<typeof trap>[]) {
      const made = setup(points);
      const { fixture, el, wait } = made;
      const settle = async () => {
        await fixture.whenStable();
        fixture.detectChanges();
      };
      // The host of the panel reads the board again when the panel says a damage was settled.
      await wait(damage);
      await settle();
      const press = async (text: string) => {
        Array.from(el.querySelectorAll('button'))
          .find((b) => b.textContent?.includes(text))!
          .click();
        await settle();
      };
      await press('Aplicar 7 de dano');
      await made.board.refresh();
      await settle();
      return { ...made, press };
    }

    it('stays on the panel while a line is on it, with no trap on the map', async () => {
      const { el } = await applied([]);
      expect(el.textContent).toContain('Toren se concentra em uma magia.');
    });

    it('takes the line, and the panel it kept, away when the map on the page changes', async () => {
      const { fixture, el, state } = await applied([]);
      state.map.set({ id: 'm2' } as never);
      await fixture.whenStable();
      fixture.detectChanges();
      expect(el.querySelector('section')).toBeNull();
    });

    it.each([
      ['Desarmar', undefined],
      ['Revelar para', trap('b', 'Fosso escondido', TrapState.ARMED)],
      ['Disparar…', undefined],
    ])('takes the line away with the next action: %s', async (action, revealed) => {
      const { el, press, answer } = await applied([trap('b', 'Fosso escondido', TrapState.ARMED)]);
      expect(el.textContent).toContain('se concentra');
      answer.revealed = revealed;
      await press(action);
      expect(el.textContent).not.toContain('se concentra');
    });
  });
});
