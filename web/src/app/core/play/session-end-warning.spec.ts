import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError, createRouterTransport } from '@connectrpc/connect';

import {
  CombatService,
  EncounterSchema,
  EncounterStatus,
  GetEncounterResponseSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { CONNECT_TRANSPORT } from '../connect/transport';
import { GameSessionSourceLive } from './game-session-source.live';

describe('GameSessionSourceLive.openFight (#1626)', () => {
  function source(answer: () => EncounterStatus | undefined) {
    const transport = createRouterTransport(({ service }) => {
      service(CombatService, {
        getEncounter: () => {
          const status = answer();
          return create(GetEncounterResponseSchema, {
            encounter: status === undefined ? undefined : create(EncounterSchema, { status }),
          });
        },
      });
    });
    TestBed.configureTestingModule({
      providers: [GameSessionSourceLive, { provide: CONNECT_TRANSPORT, useValue: transport }],
    });
    return TestBed.inject(GameSessionSourceLive);
  }

  it.each([
    ['a running combat', EncounterStatus.ACTIVE, 'active'],
    ['one in setup', EncounterStatus.SETUP, 'setup'],
    ['an ended one', EncounterStatus.ENDED, 'none'],
    ['no combat', undefined, 'none'],
  ] as const)('reads %s', async (_name, status, fight) => {
    expect(await source(() => status).openFight('camp-1')).toBe(fight);
  });

  it('lets the error of the read through', async () => {
    const failing = source(() => {
      throw new ConnectError('down', Code.Unavailable);
    });
    await expect(failing.openFight('camp-1')).rejects.toThrow('down');
  });
});
