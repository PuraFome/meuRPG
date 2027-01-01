import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  CombatantKind,
  CombatantSide,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  EncounterStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { MapSchema } from '../../../../../gen/meurpg/maps/v1/maps_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { flat } from '../../../../core/creatures/creatures-testing';
import { MapState } from '../../../../core/maps/map-state';
import { mountCombatView } from '../combat-view-testing';

// Who has no square, and what the app does about it (#1683).

const player = (placed: boolean) =>
  combatant({ id: 'p', label: 'Brisa', kind: CombatantKind.PLAYER, placed });
const npc = (id: string, label: string, side = CombatantSide.ENEMY) =>
  combatant({ id, label, side, placed: false });
const band = [
  npc('g1', 'Goblin 1'),
  npc('g2', 'Goblin 2'),
  npc('o', 'Ogro'),
  npc('l', 'Lobo', CombatantSide.PARTY),
];

function setup(over: { status?: EncounterStatus; players?: boolean; point?: boolean } = {}) {
  const mapState = new MapState(async () => ({}) as never);
  mapState.map.set(create(MapSchema, { id: 'map' }));
  mapState.points.set(over.point === false ? [] : [{ id: 'point' } as never]);
  const enc = encounter({
    status: over.status ?? EncounterStatus.SETUP,
    mapId: 'map',
    mapPointId: 'point',
    gridColumns: 8,
    gridRows: 8,
    combatants: [player(over.players ?? true), ...band],
  });
  return mountCombatView({ enc, master: true, mapState, api: { place: () => enc } });
}

const notices = (el: HTMLElement) =>
  Array.from(el.querySelectorAll('app-unplaced-notice .mr-notice')).map(flat);
const press = (el: HTMLElement, name: string) =>
  Array.from(el.querySelectorAll('button'))
    .find((b) => flat(b) === name)!
    .click();

describe('Who has no square', () => {
  it('says where the app will put them when the combat begins, and places them one by one', async () => {
    const { el, fixture, callsOf } = setup();
    expect(notices(el)[0]).toContain('4 ainda sem quadrado no mapa.');
    expect(notices(el)[0]).toContain('Goblin 1 e 2 e Ogro em volta do ponto do encontro');
    expect(notices(el)[0]).toContain('Lobo, aliado, perto do grupo');
    press(el, 'Colocar os 4 agora');
    await fixture.whenStable();
    expect(callsOf('place').map((c) => c.args[2])).toEqual(['g1', 'g2', 'o', 'l']);
  });

  it('names no point it does not know, and no group that has no square', () => {
    const { el } = setup({ point: false, players: false });
    expect(notices(el)[0]).toContain('Goblin 1 e 2, Ogro e Lobo perto do meio do mapa');
    expect(notices(el)[0]).not.toContain('perto do grupo');
    expect(notices(el)[1]).toContain(
      'Brisa está sem quadrado no mapa. Um personagem de jogador só entra no mapa quando você coloca.',
    );
    expect(notices(el)[1]).toContain('Colocar Brisa no mapa');
  });

  it('says who was left out mid fight, and tries again', async () => {
    const { el, fixture, callsOf } = setup({ status: EncounterStatus.ACTIVE });
    expect(notices(el)[0]).toContain(
      'Goblin 1 e 2, Ogro e Lobo ficaram fora do mapa: não há quadrado livre.',
    );
    press(el, 'Tentar de novo');
    await fixture.whenStable();
    expect(callsOf('place')).toHaveLength(4);
  });
});

/** A server that places one at a time and refuses who `refuse` names, as the real one does. */
function server(
  over: {
    status?: EncounterStatus;
    combatants?: ReturnType<typeof combatant>[];
    mapId?: string;
    refuse?: Readonly<Record<string, EncounterBlockedReason | 'fail'>>;
    matches?: readonly string[];
  } = {},
) {
  const mapState = new MapState(async () => ({}) as never);
  mapState.map.set(create(MapSchema, { id: over.mapId ?? 'map' }));
  let enc = encounter({
    status: over.status ?? EncounterStatus.ACTIVE,
    mapId: 'map',
    gridColumns: 8,
    gridRows: 8,
    combatants: over.combatants ?? [player(true), ...band],
  });
  const place = (...args: unknown[]) => {
    const id = args[2] as string;
    const why = over.refuse?.[id];
    if (why) {
      throw why === 'fail'
        ? new ConnectError('down', Code.Internal)
        : new ConnectError('refused', Code.FailedPrecondition, undefined, [
            { desc: EncounterBlockedSchema, value: { reason: why } },
          ]);
    }
    const combatants = enc.combatants.map((c) => (c.id === id ? { ...c, placed: true } : c));
    enc = { ...enc, revision: enc.revision + 1, combatants };
    return enc;
  };
  const api = { place, get: () => enc };
  const mounted = mountCombatView({ enc, master: true, mapState, api, matches: over.matches });
  const ids = () => mounted.callsOf('place').map((c) => c.args[2]);
  return { ...mounted, ids };
}

const NO_ROOM = EncounterBlockedReason.NO_FREE_SQUARE;

describe('Who has no square, and who the app does not place', () => {
  const owl = combatant({
    id: 'c',
    label: 'Coruja',
    kind: CombatantKind.CREATURE,
    side: CombatantSide.PARTY,
    placed: false,
  });

  for (const status of [EncounterStatus.SETUP, EncounterStatus.ACTIVE]) {
    it(`leaves a player's creature out of the NPCs' notice (status ${status})`, async () => {
      const { el, fixture, ids } = server({ status, combatants: [player(true), owl, band[0]] });
      expect(notices(el)).toHaveLength(1);
      expect(notices(el)[0]).not.toContain('Coruja');
      press(el, status === EncounterStatus.SETUP ? 'Colocar Goblin 1 agora' : 'Tentar de novo');
      await fixture.whenStable();
      expect(ids()).toEqual(['g1']);
    });
  }

  it('says nothing of a player’s creature alone', () => {
    expect(notices(server({ combatants: [player(true), owl] }).el)).toEqual([]);
  });
});

describe('"Colocar os N agora"', () => {
  it('places who is not of the party first, then the allies, each in the order’s order', async () => {
    const ally = npc('a', 'Urso', CombatantSide.PARTY);
    const { el, fixture, ids } = server({
      status: EncounterStatus.SETUP,
      combatants: [player(false), ally, band[0], band[3], band[2]],
    });
    press(el, 'Colocar os 4 agora');
    await fixture.whenStable();
    expect(ids()).toEqual(['g1', 'o', 'a', 'l']);
  });

  it('goes on past one with no room, and names only who stayed out', async () => {
    for (const status of [EncounterStatus.SETUP, EncounterStatus.ACTIVE]) {
      const { el, fixture, ids } = server({ status, refuse: { g2: NO_ROOM } });
      press(el, status === EncounterStatus.SETUP ? 'Colocar os 4 agora' : 'Tentar de novo');
      await fixture.whenStable();
      fixture.detectChanges();
      expect(ids()).toEqual(['g1', 'g2', 'o', 'l']);
      expect(notices(el)).toHaveLength(1);
      expect(notices(el)[0]).toContain('Goblin 2 ficou fora do mapa: não há quadrado livre.');
      expect(notices(el)[0]).not.toContain('Ogro');
    }
  });

  it('stops at any other refusal', async () => {
    const { el, fixture, ids } = server({ refuse: { g2: 'fail' } });
    press(el, 'Tentar de novo');
    await fixture.whenStable();
    expect(ids()).toEqual(['g1', 'g2']);
  });

  it('says no place when the page does not hold the fight’s map', () => {
    const { el } = server({ status: EncounterStatus.SETUP, mapId: 'other' });
    expect(notices(el)[0]).toContain('Goblin 1 e 2 e Ogro');
    expect(notices(el)[0]).not.toContain('meio do mapa');
    expect(notices(el)[0]).not.toContain('ponto do encontro');
  });

  it('leaves the focus on the next button, or on "Ordem" when no notice is left', async () => {
    const focusAndPress = async (
      fixture: ReturnType<typeof server>['fixture'],
      el: HTMLElement,
      name: string,
    ) => {
      Array.from(el.querySelectorAll('button'))
        .find((b) => flat(b) === name)!
        .focus();
      press(el, name);
      await fixture.whenStable();
      fixture.detectChanges();
      await fixture.whenStable();
    };
    // The laptop's layout: nothing of the master's page is in a hidden tab.
    const two = server({ combatants: [player(false), band[0]], matches: ['(min-width: 1024px)'] });
    await focusAndPress(two.fixture, two.el, 'Tentar de novo');
    expect(flat(document.activeElement as HTMLElement)).toBe('Colocar Brisa no mapa');
    await focusAndPress(two.fixture, two.el, 'Colocar Brisa no mapa');
    expect(document.activeElement).toBe(two.el.querySelector('app-order-list h2'));
  });
});
