import {
  CombatantKind,
  CombatantSide,
  type Encounter,
  EncounterMode,
  OpportunityOfferSchema,
  ReactionKind,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { create } from '@bufbuild/protobuf';

import { combatant, encounter, reactionWindow } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { PHONE_QUERY } from '../../../shared/map-view/media-query';
import { AttackSheet } from './attack-sheet/attack-sheet';
import { mountCombatView } from './combat-view-testing';
import { OpportunitySheet } from './opportunity/opportunity-sheet';
import { ReactionSheet } from './reaction-sheet/reaction-sheet';

// One question's sheet at a time, whatever asks it: a reaction window, an opportunity offer and the attack that answers it.

const PHONE = [PHONE_QUERY];

const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  characterId: 'toren-c',
  mine: true,
  placed: false,
} as never);
const goblin = combatant({ id: 'g', label: 'Goblin', placed: false } as never);

const offer = (id = 'o1') =>
  create(OpportunityOfferSchema, {
    id,
    reactorId: 't',
    reactorLabel: 'Toren',
    moverId: 'g',
    moverLabel: 'Goblin',
    forYou: true,
    attacks: [{ key: 'attack:longsword', namePt: 'Espada longa' }],
  });

const concentration = () =>
  reactionWindow({
    id: 'w1',
    kind: ReactionKind.CONCENTRATION_SAVE,
    reactorId: 't',
    reactorIsPlayer: true,
    forYou: true,
    prompt: {
      case: 'concentrationSave',
      value: { spellNamePt: 'Bênção', damageTaken: 8, dc: 10, saveBonus: 2, bonusKnown: true },
    } as never,
  } as never);

let revision = 1;
const combat = (over: object = {}): Encounter =>
  encounter({
    revision: ++revision,
    mode: EncounterMode.THEATRE,
    mapId: '',
    currentCombatantId: 'g',
    combatants: [toren, goblin],
    ...over,
  } as never);

const sword = {
  key: 'attack:longsword',
  name: 'Longsword',
  namePt: 'Espada longa',
  melee: true,
  attackBonus: 5,
  rangeFt: 5,
  damage: '1d8 + 3',
  damageTypeNamePt: 'cortante',
};

async function mount(enc: Encounter, master = false) {
  const m = mountCombatView({
    enc,
    master,
    matches: PHONE,
    turnOptions: () => ({
      options: { attacks: [{ enabled: true, attack: sword }] } as never,
      attackTargets: [],
    }),
  });
  await settle(m.fixture);
  const arrive = async (over: object) => {
    m.state.apply(combat(over));
    await settle(m.fixture);
  };
  const close = async (i: number, result?: unknown) => {
    m.opened[i].close(result);
    await settle(m.fixture);
  };
  const sheets = () => m.opened.map((o) => o.component);
  return { ...m, arrive, close, sheets };
}

describe('CombatView: one question at a time', () => {
  it('keeps the concentration sheet when an offer arrives, and opens the offer after it', async () => {
    const m = await mount(combat({ reactionWindows: [concentration()] }));
    await m.arrive({ reactionWindows: [concentration()], opportunityOffers: [offer()] });
    expect(m.sheets()).toEqual([ReactionSheet]);
    await m.close(0);
    expect(m.sheets()).toEqual([ReactionSheet, OpportunitySheet]);
  });

  it('keeps the offer sheet when a window arrives, and opens the window after it', async () => {
    const m = await mount(combat({ opportunityOffers: [offer()] }));
    await m.arrive({ opportunityOffers: [offer()], reactionWindows: [concentration()] });
    expect(m.sheets()).toEqual([OpportunitySheet]);
    await m.arrive({ reactionWindows: [concentration()] });
    await m.close(0);
    expect(m.sheets()).toEqual([OpportunitySheet, ReactionSheet]);
  });

  it('opens one of an offer and a window that come together', async () => {
    const m = await mount(combat());
    await m.arrive({ opportunityOffers: [offer()], reactionWindows: [concentration()] });
    expect(m.opened).toHaveLength(1);
  });

  it('asks a second offer after the first, one at a time', async () => {
    const both = [offer('o1'), offer('o2')];
    const m = await mount(combat({ opportunityOffers: both }));
    expect(m.sheets()).toEqual([OpportunitySheet]);
    await m.arrive({ opportunityOffers: [offer('o2')] });
    await m.close(0);
    expect(m.sheets()).toEqual([OpportunitySheet, OpportunitySheet]);
    expect((m.opened[1].config.data['offer'] as { id: string }).id).toBe('o2');
  });

  it('does not open an offer taken back while it waited', async () => {
    const m = await mount(combat({ reactionWindows: [concentration()] }));
    await m.arrive({ reactionWindows: [concentration()], opportunityOffers: [offer()] });
    await m.arrive({ reactionWindows: [concentration()] });
    await m.close(0);
    expect(m.sheets()).toEqual([ReactionSheet]);
  });

  it('keeps the attack sheet that answers an offer when a window arrives, and opens the window after it', async () => {
    const m = await mount(combat({ opportunityOffers: [offer()] }));
    const options = await (
      m.opened[0].config.data['load'] as () => Promise<{ options: unknown }>
    )();
    await m.close(0, { attackKey: 'attack:longsword', options: options.options });
    expect(m.sheets()).toEqual([OpportunitySheet, AttackSheet]);
    await m.arrive({ reactionWindows: [concentration()] });
    expect(m.opened).toHaveLength(2);
    await m.close(1, true);
    expect(m.sheets()).toEqual([OpportunitySheet, AttackSheet, ReactionSheet]);
  });

  it('asks again for an offer whose attack sheet closed without a roll', async () => {
    const m = await mount(combat({ opportunityOffers: [offer()] }));
    const options = await (
      m.opened[0].config.data['load'] as () => Promise<{ options: unknown }>
    )();
    await m.close(0, { attackKey: 'attack:longsword', options: options.options });
    await m.close(1, false);
    expect(m.sheets()).toEqual([OpportunitySheet, AttackSheet, OpportunitySheet]);
  });

  it('opens nothing of this for the master', async () => {
    const m = await mount(
      combat({ opportunityOffers: [offer()], reactionWindows: [concentration()] }),
      true,
    );
    expect(m.opened).toHaveLength(0);
  });
});
