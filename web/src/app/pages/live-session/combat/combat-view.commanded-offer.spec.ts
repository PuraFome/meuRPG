// "Oferecer ataque de oportunidade" for a commanded creature that left a reach, without a map (#874).
import {
  CombatantKind,
  CombatantSide,
  EncounterMode,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { flat } from '../../../core/creatures/creatures-testing';
import { mountCombatView } from './combat-view-testing';

const owner = combatant({
  id: 'n',
  label: 'Nádia',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'char-n',
});
const creature = (commanded: boolean) =>
  combatant({
    id: 'c',
    label: 'Canhão',
    kind: CombatantKind.CREATURE,
    side: CombatantSide.PARTY,
    ownerCharacterId: 'char-n',
    actsOnOwnerBonus: true,
    commanded,
  });
const goblin = combatant({ id: 'g', label: 'Goblin 1' });
const at = (commanded: boolean) =>
  encounter({
    mode: EncounterMode.THEATRE,
    currentCombatantId: 'n',
    combatants: [owner, creature(commanded), goblin],
  });
const settle = async (f: { detectChanges(): void; whenStable(): Promise<unknown> }) => {
  f.detectChanges();
  await f.whenStable();
  f.detectChanges();
};
const offerButton = (el: HTMLElement) =>
  [...el.querySelectorAll('button')].find(
    (b) => flat(b)?.trim() === 'Oferecer ataque de oportunidade',
  );

describe('CombatView: the master offers an attack on a commanded creature (#874)', () => {
  afterEach(() => document.querySelectorAll('.cdk-overlay-container > *').forEach((n) => n.remove()));

  it("asks who left the reach on the owner's turn, and sends the creature", async () => {
    const { fixture, el, callsOf } = mountCombatView({ enc: at(true), master: true });
    await settle(fixture);
    offerButton(el)!.click();
    await settle(fixture);
    const panel = el.querySelector('app-offer-panel')!;
    expect(flat(panel)).toContain('Quem saiu do alcance?');
    const movers = panel.querySelector('[role="radiogroup"]')!;
    const radios = [...movers.querySelectorAll<HTMLInputElement>('input')];
    expect([...movers.querySelectorAll('.row__name')].map((n) => flat(n)?.trim())).toEqual([
      'Nádia',
      'Canhão',
    ]);
    expect(radios.map((r) => r.checked)).toEqual([true, false]);
    radios[1].click();
    await settle(fixture);
    [...panel.querySelectorAll('button')].find((b) => flat(b)?.includes('Goblin 1'))!.click();
    await settle(fixture);
    expect(callsOf('offerOpportunity')[0].args.slice(1, 4)).toEqual(['enc', 'c', 'g']);
  });

  it('has no door on the turn of a player whose creature took no order', async () => {
    const { fixture, el } = mountCombatView({ enc: at(false), master: true });
    await settle(fixture);
    expect(offerButton(el)).toBeUndefined();
  });
});
