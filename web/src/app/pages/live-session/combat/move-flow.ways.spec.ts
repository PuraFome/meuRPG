import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { create } from '@bufbuild/protobuf';
import { vi } from 'vitest';

import {
  CombatantKind,
  GetMoveOptionsResponseSchema,
  MoveMode,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { fakeCombatClient } from '../../../core/combat/combat-client-testing';
import { CombatState } from '../../../core/combat/combat-state';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { MoveFlow } from './move-flow';

const flyer = combatant({ id: 'g', label: 'Gárgula', speedFlyFt: 60, col: 2, row: 2 });
const other = combatant({ id: 'z', label: 'Zumbi', col: 5, row: 5 });

function setup(isMaster: boolean, who = flyer) {
  const current = isMaster ? who : { ...who, kind: CombatantKind.PLAYER, mine: true };
  const now = encounter({
    combatants: [current, other],
    currentCombatantId: current.id,
    turnGroupIds: [current.id],
  });
  const state = new CombatState();
  state.apply(now);
  const moving = signal(false);
  const move = vi.fn(async () => ({
    encounter: now,
    stoppedEarly: false,
    lockedDoor: false,
    provoked: false,
  }));
  const moveOptions = vi.fn(
    async (_c: string, _e: string, _id: string, _j?: unknown, mode?: MoveMode) =>
      create(GetMoveOptionsResponseSchema, {
        movementLeftDft: 100,
        mode: mode || MoveMode.FLY,
        modeChoice: true,
        walkLeftDft: 100,
        flyLeftDft: 400,
      }),
  );
  const flow = TestBed.runInInjectionContext(
    () =>
      new MoveFlow({
        api: fakeCombatClient({ move, moveOptions }),
        calls: { busy: signal(false), error: signal(''), refreshAfter: async () => undefined },
        campaignId: () => 'c',
        encounter: () => state.encounter(),
        state: () =>
          ({
            moving,
            mapOpen: signal(false),
            apply: state.apply.bind(state),
            applyMove: state.applyMove.bind(state),
          }) as unknown as CombatState,
        own: () => (isMaster ? null : current),
        isMaster: () => isMaster,
        active: () => true,
        theatre: () => false,
        options: () => null,
        creatureOptions: () => new Map(),
        takeAction: async () => true,
        openSpend: () => undefined,
      }),
  );
  const settle = async () => {
    TestBed.tick();
    await Promise.resolve();
    await Promise.resolve();
    TestBed.tick();
  };
  return { flow, move, moveOptions, moving, settle };
}

describe('MoveFlow: the way of a creature that walks and flies (#1229)', () => {
  it("reads the master's two numbers with the reach off", async () => {
    const { flow, moveOptions, settle } = setup(true);
    await settle();
    expect(moveOptions).toHaveBeenCalledWith('c', 'enc', 'g', undefined);
    expect(flow.ways.ofMaster()).toEqual({
      name: 'Gárgula',
      selected: MoveMode.FLY,
      walkDft: 100,
      flyDft: 400,
      takeOffBlocked: false,
    });
    expect(flow.masterReach()).toBeNull();
  });

  it('asks nothing with the reach off for one that does not fly', async () => {
    const { moveOptions, settle } = setup(true, { ...flyer, speedFlyFt: 0 });
    await settle();
    expect(moveOptions).not.toHaveBeenCalled();
  });

  it('reads and drags in the way chosen; another token and a forced move go as before', async () => {
    const { flow, move, moveOptions, settle } = setup(true);
    await settle();
    flow.ways.setMaster(MoveMode.WALK);
    await settle();
    expect(move).not.toHaveBeenCalled();
    expect(moveOptions).toHaveBeenLastCalledWith('c', 'enc', 'g', undefined, MoveMode.WALK);
    await flow.drop({ id: 'g', col: 3, row: 2 });
    expect(move.mock.calls[0]).toEqual([
      'c',
      'enc',
      'g',
      3,
      2,
      undefined,
      undefined,
      false,
      '',
      false,
      MoveMode.WALK,
    ]);
    await flow.drop({ id: 'z', col: 6, row: 5 });
    expect(move.mock.calls[1]).toHaveLength(9);
    flow.forcedMove.set(true);
    await flow.drop({ id: 'g', col: 4, row: 2 });
    expect(move.mock.calls[2]).toHaveLength(9);
  });

  it("sends the player's walk in the way the page shows", async () => {
    const { flow, move, moving, settle } = setup(false);
    flow.open();
    await settle();
    expect(moving()).toBe(true);
    expect(flow.ways.ofMover()?.selected).toBe(MoveMode.FLY);
    flow.ways.setMover(MoveMode.WALK);
    await settle();
    await flow.confirmMove({ col: 2, row: 2 });
    expect(move.mock.calls[0].slice(7)).toEqual([false, '', false, MoveMode.WALK]);
  });
});
