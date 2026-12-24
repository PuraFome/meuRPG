// "Oferecer ataque de oportunidade" for a commanded creature that left a reach, without a map (#874).
import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
  EncounterBlockedReason,
  EncounterMode,
  OpportunityOfferSchema,
  SpellZoneMovement,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { DisabledReasonCode } from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter, spellZone } from '../../../core/combat/combat-testing';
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
  afterEach(() =>
    document.querySelectorAll('.cdk-overlay-container > *').forEach((n) => n.remove()),
  );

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

  const other = { ...creature(true), id: 'c2', label: 'Canhão 2' };
  const withTwo = (first: object, revision: number) =>
    encounter({
      revision,
      mode: EncounterMode.THEATRE,
      currentCombatantId: 'n',
      combatants: [owner, { ...creature(true), ...first }, other, goblin],
    });
  const movers = (el: HTMLElement) =>
    [...el.querySelector('app-offer-panel')!.querySelectorAll('[role="radiogroup"]')][0];
  const named = (el: HTMLElement, name: string) =>
    [...el.querySelectorAll('button')].find((b) => flat(b)?.includes(name))!;

  async function chooseCreature(enc: ReturnType<typeof at>) {
    const view = mountCombatView({ enc, master: true, api: { offerOpportunity: () => enc } });
    await settle(view.fixture);
    offerButton(view.el)!.click();
    await settle(view.fixture);
    movers(view.el).querySelectorAll('input')[1].click();
    await settle(view.fixture);
    return view;
  }

  it('chooses nobody when the chosen creature falls, asks again, and sends nothing', async () => {
    const { fixture, el, state, callsOf } = await chooseCreature(withTwo({}, 1));
    state.apply(withTwo({ defeated: true }, 2));
    await settle(fixture);
    expect(flat(el)).toContain('Quem saiu do alcance?');
    expect([...movers(el).querySelectorAll('input')].map((r) => r.checked)).toEqual([false, false]);
    const send = named(el, 'Oferecer a Goblin');
    expect(send.getAttribute('aria-disabled') ?? String(send.disabled)).toBe('true');
    send.click();
    await settle(fixture);
    expect(callsOf('offerOpportunity')).toEqual([]);
  });

  it('closes the form when the only creature leaves', async () => {
    const { fixture, el, state, view } = await chooseCreature(at(true));
    state.apply(
      encounter({
        revision: 2,
        mode: EncounterMode.THEATRE,
        currentCombatantId: 'n',
        combatants: [owner, goblin],
      }),
    );
    await settle(fixture);
    expect(el.querySelector('app-offer-panel')).toBeNull();
    expect(view.offers.offering()).toBe(false);
  });

  it('preselects who can react to the creature when nobody can to the owner', async () => {
    const enc = {
      ...at(true),
      opportunityOffers: [
        create(OpportunityOfferSchema, { id: 'o1', moverId: 'n', reactorId: 'g' }),
      ],
    };
    const { el } = await chooseCreature(enc);
    expect(named(el, 'Oferecer a Goblin')).toBeDefined();
  });

  it('puts the focus back on the door after "Não oferecer"', async () => {
    const { fixture, el } = await chooseCreature(at(true));
    const cancel = named(el, 'Não oferecer');
    cancel.focus();
    cancel.click();
    await settle(fixture);
    expect(document.activeElement).toBe(offerButton(el));
  });

  it('puts the focus back on the door after the offer is sent', async () => {
    const { fixture, el } = await chooseCreature(at(true));
    const send = named(el, 'Oferecer a Goblin');
    send.focus();
    send.click();
    await settle(fixture);
    await settle(fixture);
    expect(document.activeElement).toBe(offerButton(el));
  });
});

describe('CombatView: the sphere and the command share the bonus action (#874, RN-37)', () => {
  /** The owner's turn with the bonus action spent: the sphere's row and the creature's. */
  async function spent(on: object) {
    const enc = {
      ...at(true),
      combatants: [
        { ...owner, mine: true },
        { ...creature(true), controlledByMe: true, ...on },
        goblin,
      ],
      zones: [
        spellZone({
          id: 'z',
          spellKey: 'spell:flaming-sphere',
          spellNamePt: 'Esfera Flamejante',
          ownerCombatantId: 'n',
          moveOffered: true,
          movement: SpellZoneMovement.BONUS_ACTION,
          moveBlocked: EncounterBlockedReason.BONUS_ACTION_USED,
        }),
      ],
    };
    const { fixture, el } = mountCombatView({ enc });
    await settle(fixture);
    return {
      area: el.querySelector('app-zone-move-rows .groups__zone')!,
      command: el.querySelector('app-commanded-rows')!,
    };
  }

  it('blocks the sphere after the command, and leaves the creature its turn', async () => {
    const { area, command } = await spent({ commanded: true });
    expect(flat(area)).toContain('Ação bônus já usada');
    expect(flat(command)).toContain('Canhão');
    expect(flat(command)).not.toContain('Ação bônus já usada');
    expect(command.querySelector('button')!.getAttribute('aria-disabled')).not.toBe('true');
  });

  it('blocks both after the sphere is moved', async () => {
    const { area, command } = await spent({
      commanded: false,
      commandBlock: DisabledReasonCode.BONUS_ACTION_USED,
    });
    expect(flat(area)).toContain('Ação bônus já usada');
    expect(command.querySelector('button')!.getAttribute('aria-disabled')).toBe('true');
  });
});
