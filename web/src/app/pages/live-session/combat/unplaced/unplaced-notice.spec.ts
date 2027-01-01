import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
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
