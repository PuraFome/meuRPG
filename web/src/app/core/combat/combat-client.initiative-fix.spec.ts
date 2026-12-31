import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import { InitiativeCorrectionSchema } from '../../../gen/meurpg/play/v1/combat_pb';
import { CONNECT_TRANSPORT } from '../connect/transport';
import { CombatClient } from './combat-client';

interface Sent {
  idempotencyKey: string;
  total?: number;
  dryRun?: boolean;
  expected?: unknown;
}

function setup(fail: (n: number) => boolean = () => false) {
  TestBed.configureTestingModule({
    providers: [CombatClient, { provide: CONNECT_TRANSPORT, useValue: {} }],
  });
  const client = TestBed.inject(CombatClient);
  const sent: Sent[] = [];
  (client as unknown as { base: { client: unknown } }).base.client = {
    correctInitiative: (req: Sent) => {
      sent.push(req);
      return fail(sent.length)
        ? Promise.reject(new ConnectError('lost', Code.Unavailable))
        : Promise.resolve({ encounter: { id: 'e' }, correction: { fromRound: 3 } });
    },
  };
  return { client, sent };
}

describe('CombatClient correctInitiative', () => {
  it('asks what a total would do with a dry run, under a new key each time', async () => {
    const { client, sent } = setup();
    expect((await client.turn.previewInitiative('c', 'e', 't', 19)).fromRound).toBe(3);
    await client.turn.previewInitiative('c', 'e', 't', 19);
    expect(sent[0]).toMatchObject({ dryRun: true, total: 19, combatantId: 't' });
    expect(sent[1].idempotencyKey).not.toBe(sent[0].idempotencyKey);
  });

  it('writes with the answer the master read, and keeps the key after a lost answer', async () => {
    const { client, sent } = setup((n) => n === 1);
    const expected = create(InitiativeCorrectionSchema, { fromRound: 3 });
    await expect(client.turn.correctInitiative('c', 'e', 't', 19, expected)).rejects.toThrow();
    await client.turn.correctInitiative('c', 'e', 't', 19, expected);
    expect(sent[0]).toMatchObject({ total: 19, expected });
    expect(sent[0].dryRun).toBeUndefined();
    expect(sent[1].idempotencyKey).toBe(sent[0].idempotencyKey);
  });

  it('takes a waiting correction back with no total', async () => {
    const { client, sent } = setup();
    await client.turn.correctInitiative('c', 'e', 't', undefined, undefined);
    expect(sent[0].total).toBeUndefined();
  });
});
