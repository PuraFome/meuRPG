import { Code, ConnectError } from '@connectrpc/connect';
import { signal } from '@angular/core';

import { CombatState } from '../../../core/combat/combat-state';
import { encounter, spellZone } from '../../../core/combat/combat-testing';
import { fakeCombatClient } from '../../../core/combat/combat-client-testing';
import { ZoneFlow } from './zone-flow';

function setup(
  endSpellZone: () => Promise<unknown>,
  master = true,
  setSpellZoneMembers: () => Promise<unknown> = endSpellZone,
) {
  const openMove = vi.fn(() => true);
  const state = new CombatState();
  state.apply(encounter({ id: 'e1', zones: [spellZone({ id: 'z1' })] }));
  const busy = signal(false);
  const refreshAfter = vi.fn(async () => undefined);
  const flow = new ZoneFlow({
    api: fakeCombatClient({
      endSpellZone: vi.fn(endSpellZone),
      setSpellZoneMembers: vi.fn(setSpellZoneMembers),
    }),
    calls: { busy, refreshAfter },
    campaignId: () => 'c1',
    encounter: () => state.shown(),
    state: () => state,
    isMaster: () => master,
    openMove,
  });
  return { flow, state, busy, refreshAfter, openMove };
}

describe('ZoneFlow', () => {
  it('reads the zones of the combat for the master or a player', () => {
    expect(
      setup(async () => encounter({}))
        .flow.views()
        .map((v) => v.id),
    ).toEqual(['z1']);
    expect(setup(async () => encounter({}), false).flow.views()[0].canEnd).toBe(false);
  });

  it('ends a zone, applies the combat the server answers and is busy only meanwhile', async () => {
    let during = false;
    const next = encounter({ id: 'e1', revision: 9, zones: [] });
    const { flow, state, busy } = setup(async () => {
      during = busy();
      return next;
    });
    expect(await flow.end('z1')).toBe(true);
    expect(during).toBe(true);
    expect(busy()).toBe(false);
    expect(flow.views()).toEqual([]);
    expect(state.shown()?.revision).toBe(9);
  });

  it('says a refusal in the words of the end, and reads the combat again when it was stale', async () => {
    const { flow, refreshAfter } = setup(async () => {
      throw new ConnectError('gone', Code.NotFound);
    });
    expect(await flow.end('z1')).toBe(false);
    expect(flow.error()).toContain('não existe mais');
    expect(refreshAfter).toHaveBeenCalled();
    // the next try starts clean
    expect(flow.error()).not.toBe('');
  });

  it('makes no call while another is in the air', async () => {
    const call = vi.fn(async () => encounter({}));
    const { flow, busy } = setup(call);
    busy.set(true);
    expect(await flow.end('z1')).toBe(false);
    expect(call).not.toHaveBeenCalled();
  });

  it('opens the move picker for a zone that moves by an action, and says it is moving until it closes', () => {
    const { flow, openMove } = setup(async () => encounter({}));
    expect(flow.moving()).toBeNull();
    flow.move('z1');
    expect(openMove).toHaveBeenCalledWith('z1', expect.any(Function), false);
    expect(flow.moving()).toBe('z1');
    (openMove.mock.calls[0] as unknown as [string, () => void])[1]();
    expect(flow.moving()).toBeNull();
  });

  it('opens nothing for a viewer who may not move it, nor for a zone that is not there', () => {
    const player = setup(async () => encounter({}), false);
    player.flow.move('z1');
    const gone = setup(async () => encounter({}));
    gone.flow.move('nope');
    expect(player.openMove).not.toHaveBeenCalled();
    expect(gone.openMove).not.toHaveBeenCalled();
    expect(player.flow.moving()).toBeNull();
  });

  it('says so when the scene has no map to pick on', () => {
    const { flow, openMove } = setup(async () => encounter({}));
    openMove.mockReturnValueOnce(false);
    flow.move('z1');
    expect(flow.moving()).toBeNull();
    expect(flow.error()).toContain('mapa');
  });

  it('opens the turn row move as the caster, only for a zone the server offers', () => {
    const { flow, state, openMove } = setup(async () => encounter({}));
    flow.moveAsCaster('z1');
    expect(openMove).not.toHaveBeenCalled();
    state.apply(
      encounter({ id: 'e1', revision: 8, zones: [spellZone({ id: 'z1', moveOffered: true })] }),
    );
    flow.moveAsCaster('z1');
    expect(openMove).toHaveBeenCalledWith('z1', expect.any(Function), true);
  });
});

describe('ZoneFlow: who is in an area', () => {
  const end = async () => encounter({});

  it('closes the edit when the save worked', async () => {
    const { flow } = setup(end, true, async () => encounter({ id: 'e1', revision: 9 }));
    flow.edit('z1');
    await flow.save('z1', [], []);
    expect(flow.editing()).toBeNull();
    expect(flow.editError()).toBe('');
  });

  it('keeps the edit open on a refusal and reads the combat again', async () => {
    const { flow, refreshAfter } = setup(end, true, async () => {
      throw new ConnectError('no', Code.PermissionDenied);
    });
    flow.edit('z1');
    await flow.save('z1', [], []);
    expect(flow.editing()).toBe('z1');
    expect(flow.editError()).toBe('Só o mestre diz quem está na área.');
    expect(refreshAfter).toHaveBeenCalled();
  });

  it('closes the edit and says so when the zone is gone', async () => {
    const { flow, state } = setup(end, true, async () => {
      throw new ConnectError('gone', Code.NotFound);
    });
    flow.edit('z1');
    await flow.save('z1', [], []);
    expect(flow.editing()).toBeNull();
    expect(flow.gone()).toBe('Essa zona não existe mais. A tela foi atualizada.');
    // The notice goes with the turn.
    state.apply(encounter({ id: 'e1', revision: 12, round: 7, zones: [] }));
    expect(flow.gone()).toBe('');
  });
});
