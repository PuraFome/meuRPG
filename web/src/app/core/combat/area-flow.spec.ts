import { type MessageInitShape, create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  AreaPlacement,
  AreaTargetSchema,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  PreviewSpellAreaResponseSchema,
  SpellTargetsSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { AreaFlow, ownSquareOf, samePick } from './area-flow';
import type { AreaChoice } from './combat-client-types';
import { combatant } from './combat-testing';
import { nextTurn } from '../../../test-settle';

const answer = (
  over: {
    origin?: { col: number; row: number };
    moved?: boolean;
    targets?: MessageInitShape<typeof AreaTargetSchema>[];
  } = {},
) =>
  create(PreviewSpellAreaResponseSchema, {
    origin: over.origin ?? { col: 6, row: 4 },
    squares: [{ col: 6, row: 4 }],
    targets: over.targets ?? [{ combatantId: 'g1', label: 'Goblin 1' }],
    coverCounts: true,
    moved: over.moved ?? false,
  });

function deferred<T>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe('AreaFlow', () => {
  it('asks the server once the point is placed, never before, and lists who is inside on confirming', async () => {
    const asked: (AreaChoice | null)[] = [];
    const flow = new AreaFlow(AreaPlacement.POINT, (area) => {
      asked.push(area);
      return Promise.resolve(answer());
    });
    expect(flow.ready()).toBe(false);
    expect(await flow.confirm()).toBe(false);
    expect(asked).toEqual([]);
    flow.place({ kind: 'point', square: { col: 6, row: 4 } });
    expect(asked).toEqual([{ origin: { col: 6, row: 4 } }]);
    expect(await flow.confirm()).toBe(true);
    expect(flow.step()).toBe('list');
    expect(asked).toHaveLength(1);
  });

  it('keeps only the answer for the latest place', async () => {
    const first = deferred<ReturnType<typeof answer>>();
    const second = deferred<ReturnType<typeof answer>>();
    const queue = [first, second];
    const flow = new AreaFlow(AreaPlacement.POINT, () => queue.shift()!.promise);
    flow.place({ kind: 'point', square: { col: 1, row: 1 } });
    flow.place({ kind: 'point', square: { col: 2, row: 2 } });
    second.resolve(answer({ origin: { col: 2, row: 2 } }));
    await Promise.resolve();
    first.resolve(answer({ origin: { col: 1, row: 1 } }));
    await nextTurn();
    expect(flow.preview()?.origin).toMatchObject({ col: 2, row: 2 });
  });

  it("casts at the server's point when a wall moved it, and goes back with the point where it was", async () => {
    const flow = new AreaFlow(AreaPlacement.POINT, () =>
      Promise.resolve(answer({ origin: { col: 3, row: 4 }, moved: true })),
    );
    flow.place({ kind: 'point', square: { col: 8, row: 4 } });
    await flow.confirm();
    expect(flow.choice()).toEqual({ origin: { col: 3, row: 4 } });
    flow.back();
    expect(flow.step()).toBe('place');
    expect(flow.placed()).toEqual({ kind: 'point', square: { col: 8, row: 4 } });
  });

  it('asks before casting when nobody the caster sees is inside', async () => {
    const flow = new AreaFlow(AreaPlacement.DIRECTION, () =>
      Promise.resolve(answer({ targets: [] })),
    );
    flow.place({ kind: 'direction', direction: { dx: 1, dy: 0 } });
    await flow.confirm();
    expect(flow.nobody()).toBe(true);
    expect(flow.choice()).toEqual({ direction: { dx: 1, dy: 0 } });
  });

  it('drops a point the server says is out of range, with the reason', async () => {
    const refused = new ConnectError('far', Code.FailedPrecondition, undefined, [
      {
        desc: EncounterBlockedSchema,
        value: create(EncounterBlockedSchema, {
          reason: EncounterBlockedReason.TARGET_OUT_OF_REACH,
          missingFt: 15,
        }),
      },
    ]);
    const flow = new AreaFlow(AreaPlacement.POINT, () => Promise.reject(refused));
    flow.place({ kind: 'point', square: { col: 30, row: 4 } });
    expect(await flow.confirm()).toBe(false);
    expect(flow.placed()).toBeNull();
    expect(flow.error()).toContain('Longe demais');
    expect(flow.step()).toBe('place');
  });

  const held = (ids: string[] = ['g1']) =>
    new ConnectError('held', Code.FailedPrecondition, undefined, [
      {
        desc: EncounterBlockedSchema,
        value: create(EncounterBlockedSchema, {
          reason: EncounterBlockedReason.SQUARE_OCCUPIED,
          combatantIds: ids,
        }),
      },
    ]);
  const plain = (t: string) => t.replace(/\u00a0/g, ' ');
  const names = (id: string) => ({ g1: 'Goblin 1' })[id];

  it('keeps the map step usable when a creature holds the square, naming who the viewer has', async () => {
    const asked: (AreaChoice | null)[] = [];
    const flow = new AreaFlow(
      AreaPlacement.POINT,
      (area) => {
        asked.push(area);
        return asked.length === 1 ? Promise.reject(held()) : Promise.resolve(answer());
      },
      false,
      null,
      names,
    );
    flow.place({ kind: 'point', square: { col: 8, row: 3 } });
    expect(await flow.confirm()).toBe(false);
    expect(flow.refused()).toEqual({ col: 8, row: 3 });
    expect(flow.placed()).toBeNull();
    expect(flow.ready()).toBe(false);
    expect(plain(flow.error())).toBe('Goblin 1 está nesse espaço. Escolha um espaço livre.');
    flow.place({ kind: 'point', square: { col: 6, row: 4 } });
    expect(flow.refused()).toBeNull();
    expect(flow.error()).toBe('');
    expect(await flow.confirm()).toBe(true);
    expect(asked).toHaveLength(2);
  });

  it('forgets the refused square, with its message, when what the area is asked with changes', async () => {
    const flow = new AreaFlow(AreaPlacement.POINT, () => Promise.reject(held()));
    flow.place({ kind: 'point', square: { col: 8, row: 3 } });
    await nextTurn();
    expect(flow.refused()).toEqual({ col: 8, row: 3 });
    flow.refresh();
    expect(flow.refused()).toBeNull();
    expect(flow.error()).toBe('');
  });

  it('says only that the square is held when the detail names nobody the viewer has', async () => {
    const flow = new AreaFlow(AreaPlacement.POINT, () => Promise.reject(held([])));
    flow.place({ kind: 'point', square: { col: 8, row: 3 } });
    await nextTurn();
    expect(flow.error()).toBe('Esse espaço está ocupado. Escolha um espaço livre.');
  });

  it('ignores a late refusal for a square already left', async () => {
    const first = deferred<ReturnType<typeof answer>>();
    const queue = [first.promise, Promise.resolve(answer())];
    const flow = new AreaFlow(AreaPlacement.POINT, () => queue.shift()!);
    flow.place({ kind: 'point', square: { col: 1, row: 1 } });
    flow.place({ kind: 'point', square: { col: 2, row: 2 } });
    first.reject(held());
    await nextTurn();
    expect(flow.refused()).toBeNull();
    expect(flow.placed()).toEqual({ kind: 'point', square: { col: 2, row: 2 } });
  });

  it('goes back to the map when the cast itself refuses the square, and only then', async () => {
    const flow = new AreaFlow(
      AreaPlacement.POINT,
      () => Promise.resolve(answer()),
      false,
      null,
      names,
    );
    flow.place({ kind: 'point', square: { col: 6, row: 4 } });
    await flow.confirm();
    expect(flow.refuseCast(new ConnectError('x', Code.Unavailable))).toBe(false);
    expect(flow.step()).toBe('list');
    expect(flow.refuseCast(held())).toBe(true);
    expect(flow.step()).toBe('place');
    expect(flow.refused()).toEqual({ col: 6, row: 4 });
    expect(flow.ready()).toBe(false);
  });

  it('starts at the list for a sphere around the caster, with no point', async () => {
    const asked: (AreaChoice | null)[] = [];
    const flow = new AreaFlow(AreaPlacement.CASTER, (area) => {
      asked.push(area);
      return Promise.resolve(answer());
    });
    await flow.start();
    expect(asked).toEqual([null]);
    expect(flow.step()).toBe('list');
  });

  it('sends the own square as the point of an area kept around its caster, to the preview and the cast', async () => {
    const asked: (AreaChoice | null)[] = [];
    const flow = new AreaFlow(
      AreaPlacement.CASTER,
      (area) => {
        asked.push(area);
        return Promise.resolve(answer());
      },
      false,
      { col: 2, row: 4 },
    );
    await flow.start();
    expect(asked).toEqual([{ origin: { col: 2, row: 4 } }]);
    expect(flow.choice()).toEqual({ origin: { col: 2, row: 4 } });
  });

  it('has an own square only for a spell that keeps an area around a caster who has a square', () => {
    const keeps = create(SpellTargetsSchema, { placement: AreaPlacement.CASTER, keepsArea: true });
    const caster = combatant({ id: 'p', label: 'Toren', col: 2, row: 4 });
    expect(ownSquareOf(keeps, caster)).toEqual({ col: 2, row: 4 });
    expect(ownSquareOf({ ...keeps, keepsArea: false }, caster)).toBeNull();
    expect(ownSquareOf({ ...keeps, placement: AreaPlacement.POINT }, caster)).toBeNull();
    expect(ownSquareOf(keeps, { ...caster, placed: false })).toBeNull();
    expect(ownSquareOf(keeps, undefined)).toBeNull();
  });

  it('tells a second tap on the same place from a new one', () => {
    expect(
      samePick(
        { kind: 'point', square: { col: 1, row: 2 } },
        { kind: 'point', square: { col: 1, row: 2 } },
      ),
    ).toBe(true);
    expect(
      samePick(
        { kind: 'direction', direction: { dx: 1, dy: 0 } },
        { kind: 'direction', direction: { dx: 1, dy: 1 } },
      ),
    ).toBe(false);
  });
});
