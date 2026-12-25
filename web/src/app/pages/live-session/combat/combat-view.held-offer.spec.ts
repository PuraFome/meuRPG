// A roll held for a die's question on the attack that answers an opportunity offer: the held roll is the question, and
// the offer is not asked while it waits.

import { create } from '@bufbuild/protobuf';
import { timestampFromMs } from '@bufbuild/protobuf/wkt';

import {
  CombatantKind,
  CombatantSide,
  EncounterMode,
  HeldRollKind,
  OpportunityAttackSchema,
  OpportunityOfferSchema,
  ReactionKind,
  ReadiedKind,
  ReadiedStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import {
  AttackKind,
  SpellAttackType,
  TurnOptionsSchema,
} from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter, reactionWindow } from '../../../core/combat/combat-testing';
import { PHONE_QUERY } from '../../../shared/map-view/media-query';
import { settle } from '../../../../test-settle';
import { AttackSheet } from './attack-sheet/attack-sheet';
import { mountCombatView } from './combat-view-testing';
import { OpportunitySheet } from './opportunity/opportunity-sheet';
import { ReactionSheet } from './reaction-sheet/reaction-sheet';
import { ReadiedWindowSheet } from './readied-window-sheet/readied-window-sheet';

const sword = {
  key: 'attack:longsword',
  name: 'Longsword',
  namePt: 'Espada longa',
  kind: AttackKind.WEAPON,
  melee: true,
  attackBonus: 5,
  rangeFt: 5,
};
const held = {
  holdId: 'hold-9',
  kind: HeldRollKind.WEAPON_ATTACK,
  attackKey: sword.key,
  targetId: 'g',
  createdAt: timestampFromMs(3000),
  question: { case: 'die' as const, value: { sides: 8, fromName: 'Orla' } },
};
const offer = create(OpportunityOfferSchema, {
  id: 'o1',
  moverId: 'g',
  moverLabel: 'Goblin',
  reactorId: 't',
  reactorLabel: 'Toren',
  forYou: true,
  attacks: [create(OpportunityAttackSchema, { key: sword.key, namePt: sword.namePt })],
});
const concentration = reactionWindow({
  id: 'w1',
  kind: ReactionKind.CONCENTRATION_SAVE,
  reactorId: 't',
  reactorLabel: 'Toren',
  reactorIsPlayer: true,
  prompt: {
    case: 'concentrationSave',
    value: { spellNamePt: 'Bênção', damageTaken: 8, dc: 10, saveBonus: 2, bonusKnown: true },
  } as never,
});

const shield = reactionWindow({
  id: 'w2',
  kind: ReactionKind.SHIELD,
  reactorId: 't',
  reactorLabel: 'Toren',
  reactorIsPlayer: true,
  prompt: { case: 'shield', value: { attackerLabel: 'Goblin', slots: [] } } as never,
});
const effectSave = reactionWindow({
  id: 'w3',
  kind: ReactionKind.EFFECT_SAVE,
  reactorId: 't',
  reactorLabel: 'Toren',
  reactorIsPlayer: true,
  prompt: { case: 'effectSave', value: {} } as never,
});

/** The goblin's turn: it leaves Toren's reach; `own` is what Toren's row carries. */
function enc(
  own: object = {},
  extra: { opportunityOffers?: (typeof offer)[]; reactionWindows?: (typeof concentration)[] } = {},
  revision = 1,
) {
  return encounter({
    mode: EncounterMode.THEATRE,
    mapId: '',
    gridColumns: 0,
    gridRows: 0,
    revision,
    currentCombatantId: 'g',
    combatants: [
      combatant({
        id: 't',
        label: 'Toren',
        kind: CombatantKind.PLAYER,
        side: CombatantSide.PARTY,
        characterId: 'toren-c',
        mine: true,
        ...own,
      }),
      combatant({ id: 'g', label: 'Goblin' }),
    ],
    ...extra,
  });
}

const turn = () => ({
  options: create(TurnOptionsSchema, { attacks: [{ enabled: true, attack: sword }] }),
  attackTargets: [],
});
const answer = { attackKey: sword.key, options: turn() };

async function setup(
  start: ReturnType<typeof enc>,
  matches: string[],
  spellDetails?: (key: string) => unknown,
) {
  const m = mountCombatView({ enc: start, turnOptions: turn, matches, spellDetails });
  await settle(m.fixture, 2);
  const shown = () => m.opened.map((o) => o.component);
  const apply = async (next: ReturnType<typeof enc>) => {
    m.state.apply(next);
    await settle(m.fixture, 2);
  };
  const close = async (i: number, value?: unknown) => {
    m.opened[i].close(value);
    await settle(m.fixture, 2);
  };
  return { ...m, shown, apply, close };
}

describe.each([
  ['phone', [PHONE_QUERY]],
  ['desktop', []],
])('CombatView: a held roll on an opportunity attack (%s)', (_, matches: string[]) => {
  const offered = { opportunityOffers: [offer] };

  it('closing the die question brings no offer sheet, and the button asks it again', async () => {
    const m = await setup(enc({}, offered), matches);
    await m.close(0, answer);
    expect(m.shown()).toEqual([OpportunitySheet, AttackSheet]);
    // The sheet says which roll it keeps as soon as the server answers, before the page reads the combat again.
    (m.opened[1].config.data['onHeld'] as (id: string) => void)(held.holdId);
    await m.apply(enc({ heldRollOffer: held }, offered, 2));
    await m.close(1, false);
    expect(m.shown()).toEqual([OpportunitySheet, AttackSheet]);
    m.el.querySelector<HTMLButtonElement>('[data-testid="inspiration-pending"] button')?.click();
    await settle(m.fixture, 2);
    expect(m.shown()).toEqual([OpportunitySheet, AttackSheet, AttackSheet]);
    expect(m.opened[2].config.data['held']).toMatchObject({ offer: { holdId: held.holdId } });
  });

  it("a reload opens the held roll's sheet alone, and it has the screen", async () => {
    const m = await setup(enc({ heldRollOffer: held }, offered), matches);
    expect(m.shown()).toEqual([AttackSheet]);
    expect(m.opened[0].config.data['held']).toMatchObject({ offer: { holdId: held.holdId } });
    expect(m.state.questions.onScreen()).toBe(true);
    const both = { ...offered, reactionWindows: [concentration] };
    await m.apply(enc({ heldRollOffer: held }, both, 2));
    await m.close(0, false);
    expect(m.shown()).toEqual([AttackSheet]);
    await m.apply(enc({}, { reactionWindows: [concentration] }, 3));
    expect(m.shown()).toEqual([AttackSheet, ReactionSheet]);
  });

  it('asks the offer again once the roll is taken back', async () => {
    const m = await setup(enc({ heldRollOffer: held }, offered), matches);
    await m.close(0, false);
    expect(m.shown()).toEqual([AttackSheet]);
    await m.apply(enc({}, offered, 2));
    expect(m.shown()).toEqual([AttackSheet, OpportunitySheet]);
  });

  it('asks an offer already answered once again when its roll is taken back', async () => {
    const m = await setup(enc({}, offered), matches);
    await m.close(0, answer);
    // The sheet says which roll it keeps as soon as the server answers, before the page reads the combat again.
    (m.opened[1].config.data['onHeld'] as (id: string) => void)(held.holdId);
    await m.apply(enc({ heldRollOffer: held }, offered, 2));
    await m.close(1, false);
    await m.apply(enc({}, offered, 3));
    expect(m.shown()).toEqual([OpportunitySheet, AttackSheet, OpportunitySheet]);
  });

  const window = { reactionWindows: [concentration] };
  const die = { heldRollOffer: held };

  it('the die question goes first, and the concentration save waits without counting', async () => {
    const m = await setup(enc(die, window), matches);
    expect(m.shown()).toEqual([AttackSheet]);
    expect(m.state.questions.waits()).toBe(false);
  });

  it('opens no concentration window before the turn options arrive', async () => {
    const m = mountCombatView({
      enc: enc(die, window),
      api: { turnOptions: () => new Promise(() => undefined) },
      matches,
    });
    await settle(m.fixture, 2);
    expect(m.opened).toHaveLength(0);
    expect(m.state.questions.waits()).toBe(false);
  });

  it('opens the unmarked readied weapon window of a reload only once the die is answered', async () => {
    const readied = {
      id: 'r1',
      kind: ReadiedKind.ATTACK,
      actionKey: sword.key,
      actionNamePt: sword.namePt,
      status: ReadiedStatus.WAITING,
    };
    const fired = reactionWindow({
      id: 'w9',
      kind: ReactionKind.READIED,
      reactorId: 't',
      reactorLabel: 'Toren',
      reactorIsPlayer: true,
    });
    const reload = { reactionWindows: [fired] };
    const m = await setup(enc({ readied, heldRollOffer: held }, reload), matches);
    expect(m.shown()).toEqual([AttackSheet]);
    await m.close(0, false);
    expect(m.shown()).toEqual([AttackSheet]);
    await m.apply(enc({ readied }, reload, 2));
    expect(m.shown()).toEqual([AttackSheet, ReadiedWindowSheet]);
  });

  it('opens a question with no d20 of the character while the die is closed', async () => {
    const m = await setup(enc(die), matches);
    await m.close(0, false);
    await m.apply(enc(die, { reactionWindows: [shield] }, 2));
    expect(m.shown()).toEqual([AttackSheet, ReactionSheet]);
  });

  it('does not ask a closed die again by itself: the page button does', async () => {
    const m = await setup(enc(die), matches);
    await m.close(0, false);
    await m.apply(enc(die, window, 2));
    expect(m.shown()).toEqual([AttackSheet]);
    m.el.querySelector<HTMLButtonElement>('[data-testid="inspiration-pending"] button')?.click();
    await settle(m.fixture, 2);
    expect(m.shown()).toEqual([AttackSheet, AttackSheet]);
  });

  it('keeps Shield on screen when an offer arrives after the die was closed', async () => {
    // A die of another attack than the one the offer asks.
    const other = { heldRollOffer: { ...held, targetId: 'x' } };
    const m = await setup(enc(other), matches);
    await m.close(0, false);
    await m.apply(enc(other, { reactionWindows: [shield] }, 2));
    await m.apply(enc(other, { reactionWindows: [shield], ...offered }, 3));
    expect(m.shown()).toEqual([AttackSheet, ReactionSheet]);
  });

  it('after a reload asks the die once Shield is closed, never over it', async () => {
    const m = await setup(enc(die, { reactionWindows: [shield], ...offered }), matches);
    expect(m.shown()).toEqual([ReactionSheet]);
    await m.close(0);
    expect(m.shown()).toEqual([ReactionSheet, AttackSheet]);
  });

  it('opens no second attack sheet over the one that answers an offer', async () => {
    const m = await setup(enc({}, offered), matches);
    await m.close(0, answer);
    await m.apply(enc(die, offered, 2));
    expect(m.shown()).toEqual([OpportunitySheet, AttackSheet]);
  });

  /** A die that is not a weapon attack's: it names no attack. */
  const otherDie = (kind: HeldRollKind) => ({ heldRollOffer: { ...held, kind, attackKey: '' } });

  it('opens an offer while the die of a spell attack is held', async () => {
    const m = await setup(enc(otherDie(HeldRollKind.SPELL_ATTACK), offered), matches);
    expect(m.shown()).toEqual([OpportunitySheet]);
  });

  it.each([
    ['concentration', concentration, ReactionSheet],
    ['effect', effectSave, undefined],
  ])("opens a %s save while a save's die is held: nothing waits", async (_, w, sheet) => {
    const own = otherDie(HeldRollKind.CONCENTRATION_SAVE);
    const m = await setup(enc(own, { reactionWindows: [w] }), matches);
    expect(m.shown()).toHaveLength(1);
    if (sheet) {
      expect(m.shown()).toEqual([sheet]);
    }
  });

  const readiedSpell = (key: string) => ({
    readied: {
      id: 'r1',
      kind: ReadiedKind.SPELL,
      actionKey: key,
      actionNamePt: 'Magia',
      status: ReadiedStatus.WAITING,
    },
  });
  const fired = reactionWindow({
    id: 'w9',
    kind: ReactionKind.READIED,
    reactorId: 't',
    reactorLabel: 'Toren',
    reactorIsPlayer: true,
  });

  it('opens the window of a readied spell that is no attack while the die is closed', async () => {
    const own = readiedSpell('spell:magic-missile');
    const m = await setup(enc({ ...die, ...own }), matches, () => ({ healBySlotLevel: {} }));
    await m.close(0, false);
    await m.apply(enc({ ...die, ...own }, { reactionWindows: [fired] }, 2));
    expect(m.shown()).toEqual([AttackSheet, ReadiedWindowSheet]);
  });

  it('holds back the window of a readied spell attack while the die is held', async () => {
    const own = readiedSpell('spell:guiding-bolt');
    const ranged = () => ({ attackType: SpellAttackType.RANGED, healBySlotLevel: {} });
    const m = await setup(enc({ ...die, ...own }), matches, ranged);
    await m.close(0, false);
    await m.apply(enc({ ...die, ...own }, { reactionWindows: [fired] }, 2));
    expect(m.shown()).toEqual([AttackSheet]);
  });

  it("opens the questions once the master's answer takes the die away", async () => {
    const m = await setup(enc(die, window), matches);
    await m.apply(enc({}, window, 2));
    // The die's sheet is settled and gives way (its own spec): it closes.
    await m.close(0, false);
    expect(m.shown()).toEqual([AttackSheet, ReactionSheet]);
  });

  it('asks an offer again after a die that came over its sheet, once the die is gone', async () => {
    const other = { ...held, attackKey: sword.key, targetId: 'x' };
    const m = await setup(enc({}, offered), matches);
    await m.apply(enc({ heldRollOffer: other }, offered, 2));
    expect(m.shown()).toEqual([OpportunitySheet]);
    // The offer's sheet gives way to the die (its own spec): it closes with no answer.
    await m.close(0, null);
    expect(m.shown()).toEqual([OpportunitySheet, AttackSheet]);
    await m.apply(enc({}, offered, 3));
    await m.close(1, false);
    expect(m.shown()).toEqual([OpportunitySheet, AttackSheet, OpportunitySheet]);
  });
});
