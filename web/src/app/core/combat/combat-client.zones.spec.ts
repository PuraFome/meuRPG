import { TestBed } from '@angular/core/testing';
import { ConnectError, Code } from '@connectrpc/connect';

import { CONNECT_TRANSPORT } from '../connect/transport';
import { CombatClient } from './combat-client';
import { MasterRule } from '../../../gen/meurpg/play/v1/rule_warning_pb';

interface Req {
  readonly zoneId: string;
  readonly idempotencyKey: string;
  readonly origin?: { col: number; row: number };
  readonly campaignId: string;
  readonly encounterId: string;
  readonly byCaster?: boolean;
  readonly confirmedRules?: number[];
}

function setup(answers: (Error | null)[] = []) {
  TestBed.configureTestingModule({
    providers: [CombatClient, { provide: CONNECT_TRANSPORT, useValue: {} }],
  });
  const client = TestBed.inject(CombatClient);
  const moves: Req[] = [];
  const ends: Req[] = [];
  const answer = (into: Req[]) => (req: Req) => {
    into.push(req);
    const failure = answers.shift();
    return failure ? Promise.reject(failure) : Promise.resolve({ encounter: { id: 'enc' } });
  };
  (client as unknown as { base: { client: unknown } }).base.client = {
    moveSpellZone: answer(moves),
    endSpellZone: answer(ends),
  };
  return { client, moves, ends };
}

describe('CombatClient spell zones', () => {
  it('moves a zone to a square and returns the encounter', async () => {
    const { client, moves } = setup();
    const e = await client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 });
    expect(e.id).toBe('enc');
    expect(moves[0]).toMatchObject({
      campaignId: 'c',
      encounterId: 'e',
      zoneId: 'z1',
      origin: { col: 4, row: 5 },
    });
    expect(moves[0].idempotencyKey).not.toBe('');
  });

  it('sends no field of the master for a player move or the master free move', async () => {
    const { client, moves } = setup();
    await client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 });
    expect(moves[0]).not.toHaveProperty('byCaster');
    expect(moves[0]).not.toHaveProperty('confirmedRules');
  });

  it('sends by_caster for the master acting, and the confirmed rules under another key', async () => {
    const { client, moves } = setup();
    await client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 }, true);
    await client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 }, true, [
      MasterRule.SPELL_RANGE,
    ]);
    expect(moves[0]).toMatchObject({ byCaster: true });
    expect(moves[0]).not.toHaveProperty('confirmedRules');
    expect(moves[1]).toMatchObject({
      byCaster: true,
      confirmedRules: [MasterRule.SPELL_RANGE],
    });
    expect(moves[1].idempotencyKey).not.toBe(moves[0].idempotencyKey);
  });

  it('keeps the key of the same move after a lost answer, and renews it after success', async () => {
    const { client, moves } = setup([new ConnectError('lost', Code.Unavailable)]);
    await expect(
      client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 }),
    ).rejects.toBeInstanceOf(ConnectError);
    await client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 });
    await client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 });
    expect(moves[1].idempotencyKey).toBe(moves[0].idempotencyKey);
    expect(moves[2].idempotencyKey).not.toBe(moves[1].idempotencyKey);
  });

  it('takes a new key for another square', async () => {
    const { client, moves } = setup([new ConnectError('lost', Code.Unavailable)]);
    await expect(
      client.casts.moveSpellZone('c', 'e', 'z1', { col: 4, row: 5 }),
    ).rejects.toBeInstanceOf(ConnectError);
    await client.casts.moveSpellZone('c', 'e', 'z1', { col: 5, row: 5 });
    expect(moves[1].idempotencyKey).not.toBe(moves[0].idempotencyKey);
  });

  it('sends a list in the place of the square without a map, keyed by the list', async () => {
    const { client, moves } = setup([new ConnectError('lost', Code.Unavailable)]);
    await expect(client.casts.moveSpellZone('c', 'e', 'z1', ['a'])).rejects.toBeInstanceOf(
      ConnectError,
    );
    await client.casts.moveSpellZone('c', 'e', 'z1', ['a']);
    await client.casts.moveSpellZone('c', 'e', 'z1', ['a', 'b']);
    expect(moves[0]).toMatchObject({ combatantIds: ['a'] });
    expect(moves[0]).not.toHaveProperty('origin');
    expect(moves[1].idempotencyKey).toBe(moves[0].idempotencyKey);
    expect(moves[2].idempotencyKey).not.toBe(moves[1].idempotencyKey);
  });

  it('ends a zone with a key kept across retries and renewed after success', async () => {
    const { client, ends } = setup([new ConnectError('lost', Code.Unavailable)]);
    await expect(client.casts.endSpellZone('c', 'e', 'z1')).rejects.toBeInstanceOf(ConnectError);
    await client.casts.endSpellZone('c', 'e', 'z1');
    await client.casts.endSpellZone('c', 'e', 'z1');
    expect(ends[0]).toMatchObject({ campaignId: 'c', encounterId: 'e', zoneId: 'z1' });
    expect(ends[1].idempotencyKey).toBe(ends[0].idempotencyKey);
    expect(ends[2].idempotencyKey).not.toBe(ends[1].idempotencyKey);
  });
});

describe('CombatClient who is in a zone', () => {
  it('sends the new list and the one read, and keeps the key only for the same pair', async () => {
    TestBed.configureTestingModule({
      providers: [CombatClient, { provide: CONNECT_TRANSPORT, useValue: {} }],
    });
    const client = TestBed.inject(CombatClient);
    const sent: { idempotencyKey: string; members: unknown[]; seen: unknown[] }[] = [];
    (client as unknown as { base: { client: unknown } }).base.client = {
      setSpellZoneMembers: (req: (typeof sent)[number]) => {
        sent.push(req);
        return Promise.reject(new ConnectError('lost', Code.Unavailable));
      },
    };
    const members = [{ combatantId: 'a', near: true }];
    const call = (seen: typeof members) =>
      client.casts.setSpellZoneMembers('c', 'e', 'z1', members, seen).catch(() => undefined);
    await call([]);
    await call([]);
    await call(members);
    expect(sent[0]).toMatchObject({ zoneId: 'z1', members, seen: [] });
    expect(sent[1].idempotencyKey).toBe(sent[0].idempotencyKey);
    expect(sent[2].idempotencyKey).not.toBe(sent[0].idempotencyKey);
  });
});
