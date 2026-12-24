import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Code, ConnectError } from '@connectrpc/connect';

import { CONNECT_TRANSPORT } from '../connect/transport';
import { CombatClient } from './combat-client';

type Req = Record<string, unknown>;

function setup(answers: (ConnectError | null)[] = []) {
  TestBed.configureTestingModule({
    providers: [provideRouter([]), { provide: CONNECT_TRANSPORT, useValue: {} }],
  });
  const client = TestBed.inject(CombatClient);
  const moves: Req[] = [];
  const previews: Req[] = [];
  (client as unknown as { base: { client: unknown } }).base.client = {
    moveSpellZone: (req: Req) => {
      moves.push(req);
      const failure = answers.shift();
      return failure ? Promise.reject(failure) : Promise.resolve({ encounter: { id: 'enc' } });
    },
    previewSpellZoneMove: (req: Req) => {
      previews.push(req);
      return Promise.resolve({});
    },
  };
  return { client, moves, previews };
}

const lost = () => new ConnectError('lost', Code.Unavailable);

describe('CombatClient and the sphere', () => {
  it('previews a move without a key, with by_caster only when the master acts', async () => {
    const { client, previews } = setup();
    await client.casts.previewSpellZoneMove('c', 'e', 'z', { col: 3, row: 2 });
    await client.casts.previewSpellZoneMove('c', 'e', 'z', { col: 3, row: 2 }, true);
    expect(previews[0]).toEqual({
      campaignId: 'c',
      encounterId: 'e',
      zoneId: 'z',
      origin: { col: 3, row: 2 },
    });
    expect(previews[1]['byCaster']).toBe(true);
  });

  it('sends the creature hit, and nobody as an empty id, never a list', async () => {
    const { client, moves } = setup();
    await client.casts.moveSpellZone('c', 'e', 'z', { rammedId: 'g2' });
    await client.casts.moveSpellZone('c', 'e', 'z', { rammedId: '' });
    expect(moves[0]['rammedId']).toBe('g2');
    expect(moves[1]['rammedId']).toBe('');
    expect('combatantIds' in moves[0] || 'origin' in moves[0]).toBe(false);
  });

  it('keys the move by the creature hit', async () => {
    const { client, moves } = setup([lost(), lost()]);
    const move = (rammedId: string) => client.casts.moveSpellZone('c', 'e', 'z', { rammedId });
    await expect(move('g2')).rejects.toBeInstanceOf(ConnectError);
    await expect(move('bento')).rejects.toBeInstanceOf(ConnectError);
    await move('g2');
    expect(moves[1]['idempotencyKey']).not.toBe(moves[0]['idempotencyKey']);
    expect(moves[2]['idempotencyKey']).toBe(moves[0]['idempotencyKey']);
  });
});
