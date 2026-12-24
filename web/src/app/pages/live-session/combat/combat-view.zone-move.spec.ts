// The turn's row that moves an area the caster keeps (RN-37), from the screen to the sheet it opens: who moves, and who has no row.
import {
  CombatantKind,
  CombatantSide,
  SpellZoneMovement,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { nextTurn } from '../../../../test-settle';
import { combatant, encounter, spellZone } from '../../../core/combat/combat-testing';
import { mountCombatView } from './combat-view-testing';
import { ZoneMoveSheet } from './zone-move/zone-move-sheet';

const druid = combatant({
  id: 'bartolo',
  label: 'Bartolo',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'bartolo-c',
});
const beam = spellZone({
  id: 'z',
  movement: SpellZoneMovement.ACTION,
  moveRangeFt: 60,
  moveOffered: true,
});
const fight = (mine: boolean) =>
  encounter({
    currentCombatantId: 'bartolo',
    combatants: [{ ...druid, mine }, combatant({ id: 'g', label: 'Goblin' })],
    zones: [beam],
  });

async function mount(master: boolean) {
  const mounted = mountCombatView({
    enc: fight(!master),
    master,
    matches: ['(min-width: 1024px)'],
  });
  mounted.mapState.setMap({
    id: 'map',
    name: 'Cripta do Corvo',
    image: { url: '/m.png', width: 100, height: 100 },
  } as never);
  const settle = async () => {
    mounted.fixture.detectChanges();
    await mounted.fixture.whenStable();
    await nextTurn();
    mounted.fixture.detectChanges();
  };
  await settle();
  const spoken = (b: HTMLElement) => {
    const copy = b.cloneNode(true) as HTMLElement;
    copy.querySelectorAll('mat-icon').forEach((i) => i.remove());
    return (b.getAttribute('aria-label') ?? copy.textContent)?.trim();
  };
  const button = (name: string) =>
    [...mounted.el.querySelectorAll('button')].find((b) => spoken(b) === name);
  const movers = () =>
    mounted.opened.filter((o) => o.component === ZoneMoveSheet).map((o) => o.config.data['mover']);
  return { button, movers, settle };
}

describe('CombatView: the row that moves an area', () => {
  it('opens the sheet as the player who cast it', async () => {
    const { button, movers } = await mount(false);
    button('Mover o Raio Lunar')!.click();
    expect(movers()).toEqual(['player']);
  });

  it('is not there for the master until they act for the caster, and then opens the sheet for the caster', async () => {
    const { button, movers, settle } = await mount(true);
    expect(button('Mover o Raio Lunar')).toBeUndefined();
    button('Agir por Bartolo')!.click();
    await settle();
    button('Mover o Raio Lunar')!.click();
    expect(movers()).toEqual(['actFor']);
  });
});
