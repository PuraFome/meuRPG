import { create } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';

import {
  WatchGameSessionResponse_CharacterInfusionsChangedSchema,
  WatchGameSessionResponse_TableScreenChangedSchema,
  WatchGameSessionResponse_VitalsChangedSchema,
} from '../../../gen/meurpg/play/v1/play_pb';
import { toLiveEvent } from './live-event-map';

describe('toLiveEvent: table_screen_changed', () => {
  it('maps the presence and the revision', () => {
    const lostAt = new Date(2026, 0, 5, 21, 14);
    const value = create(WatchGameSessionResponse_TableScreenChangedSchema, {
      open: false,
      lostAt: timestampFromDate(lostAt),
      choiceRevision: 6,
      presenceKnown: true,
    });
    expect(toLiveEvent({ case: 'tableScreenChanged', value })).toEqual({
      kind: 'tableScreenChanged',
      open: false,
      lostAt,
      choiceRevision: 6,
      presenceKnown: true,
    });
  });

  it('has no lostAt while a tab is open', () => {
    const value = create(WatchGameSessionResponse_TableScreenChangedSchema, {
      open: true,
      choiceRevision: 1,
      presenceKnown: true,
    });
    expect(toLiveEvent({ case: 'tableScreenChanged', value })).toMatchObject({
      open: true,
      lostAt: null,
    });
  });
});

describe('toLiveEvent: character_infusions_changed', () => {
  it('reads like any other change of a character: the open sheet reads again', () => {
    const value = create(WatchGameSessionResponse_CharacterInfusionsChangedSchema, {
      characterId: 'c1',
    });
    expect(toLiveEvent({ case: 'characterInfusionsChanged', value })).toEqual({
      kind: 'characterChanged',
      characterId: 'c1',
    });
  });
});

describe('toLiveEvent: vitals_changed', () => {
  const map = (corrected: boolean) =>
    toLiveEvent({
      case: 'vitalsChanged',
      value: create(WatchGameSessionResponse_VitalsChangedSchema, {
        vitals: { characterId: 'c1' },
        corrected,
      }),
    });

  it("carries the master's correction, and nothing of one for any other change (#1920)", () => {
    expect(map(true)).toMatchObject({ kind: 'vitals', corrected: true });
    expect(map(false)).not.toHaveProperty('corrected', true);
  });
});
