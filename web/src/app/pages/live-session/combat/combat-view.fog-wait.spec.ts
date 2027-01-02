import { CombatantKind, EncounterMode } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { FogView } from '../../../core/maps/fog-view';
import { mapMessage } from '../../../core/maps/map-builders-testing';
import { MapState } from '../../../core/maps/map-state';
import { visionResponse } from '../../../core/maps/vision-testing';
import { mountCombatView } from './combat-view-testing';

const me = combatant({ id: 'p', label: 'Toren', kind: CombatantKind.PLAYER, mine: true });

function mount(fog: FogView | null, master = false) {
  const mapState = new MapState(async () => ({}) as never);
  mapState.map.set(mapMessage('m1', 'Caverna', { fogEnabled: true, gridColumns: 8, gridRows: 6 }));
  return mountCombatView({
    enc: encounter({ mode: EncounterMode.GRID, mapId: 'm1', combatants: [me] }),
    master,
    mapState,
    inputs: { fog },
  });
}

const fogView = (read: () => Promise<ReturnType<typeof visionResponse>>) =>
  new FogView(
    read,
    async () => ({}) as never,
    () => true,
  );

const drawn = (el: HTMLElement) => el.querySelectorAll('app-combat-map').length;

describe('CombatView: a player on a map with fog, before the vision', () => {
  it('draws no map while the vision has not arrived', () => {
    const { el } = mount(fogView(() => new Promise(() => undefined)));
    expect(drawn(el)).toBe(0);
    expect(el.textContent).toContain('Carregando o mapa...');
  });

  it('draws no map when the read fails', async () => {
    const fog = fogView(async () => Promise.reject(new Error('fora do ar')));
    await fog.open('m1');
    const { el } = mount(fog);
    expect(drawn(el)).toBe(0);
    expect(el.textContent).toContain('Carregando o mapa...');
  });

  it('draws it once the vision is there', async () => {
    const fog = fogView(async () => visionResponse(Array(6).fill('BBBBBBBB')));
    await fog.open('m1');
    const { el } = mount(fog);
    expect(drawn(el)).toBeGreaterThan(0);
  });
});
