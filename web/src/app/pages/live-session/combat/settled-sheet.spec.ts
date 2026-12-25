// A question's sheet with nothing left to ask gives way to the next question of this player; one that still asks keeps the
// screen, with what was typed. The four sheets of the reaction windows, each one over its own component.
import { ApplicationRef, type Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';

import { DiceMode, DicePreference } from '../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  GetTurnOptionsResponseSchema,
  HeldRollKind,
  PendingDamageSchema,
  PendingDamageStatus,
  ReactionKind,
  ReadiedActionSchema,
  ReadiedKind,
  ReadiedStatus,
  SpellCastSchema,
  SpellTargetsSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { ContestStatus, HideAttemptStatus } from '../../../../gen/meurpg/play/v1/contest_types_pb';
import {
  EffectPhase,
  EffectSaveResultSchema,
} from '../../../../gen/meurpg/play/v1/lasting_effects_pb';
import {
  ActionEconomy,
  ActionOptionSchema,
  FeatureTargetWho,
  SpellDetailsSchema,
  TurnOptionsSchema,
} from '../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../core/combat/combat-client-testing';
import { CombatState } from '../../../core/combat/combat-state';
import { combatant, encounter, reactionWindow } from '../../../core/combat/combat-testing';
import { sheetWindow } from '../../../core/combat/reactions';
import { ReleaseAsking } from '../../../core/combat/release-question';
import { SpellCatalog } from '../../../core/combat/spell-catalog';
import { ContestClient } from '../../../core/combat/contest-client';
import { ContestState } from '../../../core/combat/contest-state';
import {
  FakeContestClient,
  contestView,
  hideAttempt,
  skillOption,
} from '../../../core/combat/contest-testing';
import { EffectsClient } from '../../../core/effects/effects-client';
import { heldLucky } from '../../../core/held-rolls/held-roll-testing';
import { ResourceClient } from '../../../core/resources/resources-client';
import { RollAnimator } from '../../../shared/roll-overlay/roll-animator';
import { ContestAnswerSheet } from './contest-answer-sheet/contest-answer-sheet';
import { HideSheet } from './hide-sheet/hide-sheet';
import { EffectSaveSheet } from '../effects/effect-save-sheet/effect-save-sheet';
import { FeatureWindowSheet } from './feature-window-sheet/feature-window-sheet';
import { ReactionSheet } from './reaction-sheet/reaction-sheet';
import { ReadiedWindowSheet } from './readied-window-sheet/readied-window-sheet';

type Window = ReturnType<typeof reactionWindow>;

const flat = (n: Element | null | undefined) =>
  (n?.textContent ?? '')
    .replace(/\s+/g, ' ')
    .replace(/\u00a0/g, ' ')
    .trim();

function win(id: string, over: object): Window {
  return reactionWindow({
    id,
    reactorId: 'me',
    reactorLabel: 'Brisa',
    reactorIsPlayer: true,
    forYou: true,
    ...over,
  } as never);
}

const shield = (id = 'w1') =>
  win(id, {
    kind: ReactionKind.SHIELD,
    prompt: {
      case: 'shield',
      value: {
        attackerLabel: 'Goblin',
        spellNamePt: 'Escudo',
        slots: [{ level: 1, pact: false, free: 2 }],
      },
    },
  });
const concentration = () =>
  win('w1', {
    kind: ReactionKind.CONCENTRATION_SAVE,
    prompt: {
      case: 'concentrationSave',
      value: { spellNamePt: 'Bênção', damageTaken: 8, dc: 10, saveBonus: 2, bonusKnown: true },
    },
  });
const deflect = () =>
  win('w1', {
    kind: ReactionKind.DEFLECT_MISSILES,
    prompt: {
      case: 'deflectMissiles',
      value: { attackerLabel: 'Goblin', damage: 9, dieSides: 10, flatBonus: 8, monkLevel: 5 },
    },
  });
const throwStep = () =>
  win('w2', {
    kind: ReactionKind.DEFLECT_MISSILES,
    secondStep: true,
    prompt: { case: 'deflectThrow', value: { kiLeft: 2, normalRangeFt: 20, longRangeFt: 60 } },
  });
const effectSave = () =>
  win('w1', {
    kind: ReactionKind.EFFECT_SAVE,
    prompt: {
      case: 'effectSave',
      value: {
        effectId: 'e1',
        sourceNamePt: 'Imobilizar Pessoa',
        ability: 'wis',
        abilityNamePt: 'Sabedoria',
        phase: EffectPhase.END,
        modifier: 1,
        bonusKnown: true,
        mode: 'normal',
        modeSourcesPt: [],
        extraDice: [],
      },
    },
  });
const feature = () =>
  win('w1', {
    kind: ReactionKind.FEATURE,
    trigger: {
      actorId: 'z1',
      actorLabel: 'Zumbi 1',
      actionKey: 'feature:halo',
      actionNamePt: 'Halo de esporos',
    },
  });
const readied = () => win('w1', { kind: ReactionKind.READIED });

/** The next question of the same player, one of another player and one that is the master's card. */
const next = () => shield('next');
const others = () => [
  win('other', { ...shield(), id: 'other', forYou: false }),
  win('check', { prompt: { case: 'masterCheck', value: {} } }),
];

describe('the sheet of a question, when another question comes', () => {
  const close = vi.fn();
  const api = {
    answerReaction: vi.fn(),
    resolveConcentrationSave: vi.fn(),
    markReactionRolling: vi.fn(),
    rollDamage: vi.fn(),
  };
  const effects = { rollEffectSave: vi.fn() };
  let state: CombatState;
  let revision = 1;
  let pendings: object[] = [];

  const me = (over: object = {}) => combatant({ id: 'me', label: 'Brisa', mine: true, ...over });
  const combat = (windows: readonly Window[], mine = me()) =>
    encounter({
      revision: ++revision,
      combatants: [mine, combatant({ id: 'z1', label: 'Zumbi 1' })],
      reactionWindows: windows,
    } as never);

  beforeEach(() => {
    for (const fn of [close, ...Object.values(api), effects.rollEffectSave]) {
      fn.mockReset();
    }
    api.markReactionRolling.mockImplementation(async () => combat([deflect()]));
    pendings = [];
  });

  async function open(
    component: Type<unknown>,
    window: Window,
    data: object = {},
    mine = me(),
  ): Promise<ReturnType<typeof screen>> {
    state = new CombatState();
    state.apply(combat([window], mine));
    state.noteReactionOpened(window.id);
    // The host's word, as `ReactionSheets` says it: the first window of this player it has not opened.
    state.questions.source('window', () => {
      const next = sheetWindow(state.encounter()!);
      return !!next && next.id !== window.id;
    });
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        {
          provide: MAT_DIALOG_DATA,
          useValue: {
            campaignId: 'c',
            encounterId: 'enc',
            window,
            round: 2,
            state,
            usage: [{ level: 1, total: 2, used: 0 }],
            pact: null,
            armorClass: 15,
            diceMode: DiceMode.PLAYERS_CHOOSE,
            preference: DicePreference.APP,
            ...data,
          },
        },
        { provide: MatDialogRef, useValue: { close, disableClose: false } },
        {
          provide: CombatClient,
          useValue: fakeCombatClient({
            ...api,
            turnOptions: async () =>
              create(GetTurnOptionsResponseSchema, {
                pendingDamages: pendings as never,
                options: create(TurnOptionsSchema, {
                  featureActions: [
                    create(ActionOptionSchema, {
                      enabled: true,
                      targetMin: 1,
                      targetMax: 1,
                      targetWho: FeatureTargetWho.ENEMY,
                      action: {
                        key: 'feature:halo',
                        namePt: 'Halo de esporos',
                        economy: ActionEconomy.REACTION,
                      },
                    } as never),
                  ],
                }),
                featureTargets: [
                  {
                    actionKey: 'feature:halo',
                    targets: [
                      { target: { combatantId: 'z1', label: 'Zumbi 1' } },
                      { target: { combatantId: 'z2', label: 'Zumbi 2' } },
                    ],
                  },
                ],
                spellTargets: [
                  create(SpellTargetsSchema, {
                    spellKey: 'spell:magic-missile',
                    maxTargets: 3,
                    darts: [{ slotLevel: 1, darts: 3 }],
                    targets: [{ combatantId: 'z1', label: 'Zumbi 1' }],
                  } as never),
                ],
              }),
          }),
        },
        { provide: EffectsClient, useValue: effects },
        { provide: ContestClient, useValue: new FakeContestClient().as() },
        { provide: ResourceClient, useValue: {} },
        { provide: RollAnimator, useValue: { play: vi.fn() } },
        {
          provide: SpellCatalog,
          useValue: {
            details: async () =>
              create(SpellDetailsSchema, { spell: { key: 'spell:magic-missile' } } as never),
          },
        },
      ],
    });
    const s = screen(component);
    await s.settle();
    return s;
  }

  function screen(component: Type<unknown>) {
    const fixture = TestBed.createComponent(component);
    const el = fixture.nativeElement as HTMLElement;
    const settle = async () => {
      fixture.detectChanges();
      await TestBed.inject(ApplicationRef).whenStable();
      TestBed.inject(ApplicationRef).tick();
      fixture.detectChanges();
    };
    const click = async (text: string) => {
      Array.from(el.querySelectorAll('button'))
        .find((b) => flat(b).includes(text))!
        .click();
      await settle();
    };
    const input = () => el.querySelector('input:not([type=radio])') as HTMLInputElement;
    const type = async (value: string) => {
      input().value = value;
      input().dispatchEvent(new Event('input'));
      await settle();
    };
    /** The combat as the server sends it next: these windows wait. */
    const arrive = async (windows: readonly Window[], mine = me()) => {
      state.apply(combat(windows, mine));
      await settle();
    };
    return { el, settle, click, input, type, arrive };
  }

  /** A call that never comes back. */
  const inAir = () => new Promise<never>(() => undefined);

  describe('the reaction sheet', () => {
    const shielded = (windows: readonly Window[]) => async () => ({
      encounter: combat(windows),
      result: {
        used: true,
        nextWindowId: '',
        result: { case: 'shield', value: { stopped: true } },
      },
    });

    it('shows its result and stays while no other question of this player waits', async () => {
      api.answerReaction.mockImplementation(shielded(others()));
      const s = await open(ReactionSheet, shield());
      await s.click('Conjurar Escudo');
      expect(flat(s.el)).toContain('Fechar');
      expect(close).not.toHaveBeenCalled();
    });

    it('closes from its result when another question comes', async () => {
      api.answerReaction.mockImplementation(shielded([]));
      const s = await open(ReactionSheet, shield());
      await s.click('Conjurar Escudo');
      await s.arrive([next()]);
      expect(close).toHaveBeenCalledTimes(1);
    });

    it('closes when the window is gone and another question waits', async () => {
      const s = await open(ReactionSheet, shield());
      await s.arrive([]);
      expect(close).not.toHaveBeenCalled();
      await s.arrive([next()]);
      expect(close).toHaveBeenCalledTimes(1);
    });

    it('keeps an unanswered question and the number typed in it', async () => {
      const s = await open(ReactionSheet, concentration());
      await s.click('Digitar o resultado');
      await s.type('14');
      await s.arrive([concentration(), next()]);
      expect(close).not.toHaveBeenCalled();
      expect(s.input().value).toBe('14');
    });

    it('stays while its call is in the air', async () => {
      api.answerReaction.mockImplementation(inAir);
      const s = await open(ReactionSheet, shield());
      await s.click('Conjurar Escudo');
      await s.arrive([next()]);
      expect(close).not.toHaveBeenCalled();
    });

    it('stays while the roll is held for a question', async () => {
      api.resolveConcentrationSave.mockImplementation(async () => ({
        encounter: combat([concentration()]),
        held: heldLucky(),
      }));
      const s = await open(ReactionSheet, concentration());
      await s.click('Rolar no app');
      await s.arrive([concentration(), next()]);
      expect(close).not.toHaveBeenCalled();
    });

    it('stays while the caught missile can be thrown back', async () => {
      api.answerReaction.mockImplementation(async () => ({
        encounter: combat([throwStep()]),
        result: {
          used: true,
          nextWindowId: 'w2',
          result: {
            case: 'deflectMissiles',
            value: { damageBefore: 9, damageAfter: 0, caught: true, throwBackAvailable: true },
          },
        },
      }));
      const s = await open(ReactionSheet, deflect());
      await s.click('Usar Defletir Projéteis');
      await s.arrive([throwStep(), next()]);
      expect(flat(s.el)).toContain('Devolver');
      expect(close).not.toHaveBeenCalled();
      await s.arrive([next()]);
      expect(close).toHaveBeenCalledTimes(1);
    });
  });

  describe("the feature window's sheet", () => {
    const load = () => TestBed.inject(CombatClient).moves.turnOptions('c', 'enc', 'me');

    it('keeps an unanswered question and the creature chosen in it', async () => {
      const s = await open(FeatureWindowSheet, feature(), { load });
      const radios = () => s.el.querySelectorAll<HTMLInputElement>('input[type=radio]');
      radios()[1].click();
      await s.arrive([feature(), next()]);
      expect(close).not.toHaveBeenCalled();
      expect(radios()[1].checked).toBe(true);
    });

    it('stays while its call is in the air', async () => {
      api.answerReaction.mockImplementation(inAir);
      const s = await open(FeatureWindowSheet, feature(), { load });
      await s.click('Não usar');
      await s.arrive([next()]);
      expect(close).not.toHaveBeenCalled();
    });

    it('closes when its window is gone and another question waits, and stays with none', async () => {
      const s = await open(FeatureWindowSheet, feature(), { load });
      await s.arrive(others());
      expect(close).not.toHaveBeenCalled();
      await s.arrive([next()]);
      expect(close).toHaveBeenCalledTimes(1);
    });
  });

  describe("the readied action's sheet", () => {
    const row = create(ReadiedActionSchema, {
      id: 'r1',
      triggerText: 'Quando o zumbi passar pela porta',
      kind: ReadiedKind.SPELL,
      actionKey: 'spell:magic-missile',
      actionNamePt: 'Mísseis Mágicos',
      targetCombatantId: 'z1',
      slotLevel: 1,
      status: ReadiedStatus.WAITING,
    } as never);
    const caster = () => me({ readied: row });
    const sheet = () =>
      open(
        ReadiedWindowSheet,
        readied(),
        {
          readied: row,
          reactorLabel: 'Brisa',
          diceMode: DiceMode.PHYSICAL,
          preference: DicePreference.PHYSICAL,
        },
        caster(),
      );
    const damage = (status: PendingDamageStatus) =>
      create(PendingDamageSchema, {
        id: 'p1',
        attackerId: 'me',
        targetId: 'z1',
        attackKey: 'spell:magic-missile',
        status,
        diceCount: 2,
        diceSides: 4,
      } as never);
    async function release(s: ReturnType<typeof screen>) {
      for (let i = 0; i < 3; i++) {
        (s.el.querySelector('button[aria-label^="Pôr um dardo"]') as HTMLButtonElement).click();
        await s.settle();
      }
      (s.el.querySelector('[data-use]') as HTMLButtonElement).click();
      await s.settle();
    }

    it('keeps an unanswered question', async () => {
      const s = await sheet();
      await s.arrive([readied(), next()], caster());
      expect(close).not.toHaveBeenCalled();
    });

    it('keeps the damage still to roll and its typed sum, and closes once it is rolled', async () => {
      api.answerReaction.mockImplementation(async () => ({
        encounter: combat([], caster()),
        cast: create(SpellCastSchema, {
          spellKey: 'spell:magic-missile',
          targets: [{ combatantId: 'z1' }],
          pendingDamages: [damage(PendingDamageStatus.AWAITING_ROLL)],
        } as never),
      }));
      api.rollDamage.mockImplementation(async () => ({
        encounter: combat([next()], caster()),
        pending: damage(PendingDamageStatus.APPLIED),
        cast: [],
      }));
      pendings = [damage(PendingDamageStatus.AWAITING_ROLL)];
      const s = await sheet();
      await release(s);
      await s.type('5');
      await s.arrive([next()], caster());
      expect(close).not.toHaveBeenCalled();
      expect(s.input().value).toBe('5');
      await s.click('Confirmar 5');
      expect(close).toHaveBeenCalledTimes(1);
    });

    it('closes when its window is gone and another question waits, and stays with none', async () => {
      const s = await sheet();
      await s.arrive([], caster());
      expect(close).not.toHaveBeenCalled();
      await s.arrive([next()], caster());
      expect(close).toHaveBeenCalledTimes(1);
    });
  });

  describe("the effect's saving throw sheet", () => {
    const passed = (windows: readonly Window[]) => async () => ({
      encounter: combat(windows),
      result: create(EffectSaveResultSchema, { d20: 12, modifier: 1, total: 13, saved: true }),
    });

    it('shows its result and stays while no other question of this player waits', async () => {
      effects.rollEffectSave.mockImplementation(passed(others()));
      const s = await open(EffectSaveSheet, effectSave());
      await s.click('Rolar no app');
      expect(flat(s.el)).toContain('Passou');
      expect(close).not.toHaveBeenCalled();
    });

    it('closes from its result when another question waits', async () => {
      effects.rollEffectSave.mockImplementation(passed([next()]));
      const s = await open(EffectSaveSheet, effectSave());
      await s.click('Rolar no app');
      expect(close).toHaveBeenCalledTimes(1);
    });

    it('closes when its window is gone and another question waits', async () => {
      const s = await open(EffectSaveSheet, effectSave());
      await s.arrive([next()]);
      expect(close).toHaveBeenCalledTimes(1);
    });

    it('keeps an unanswered question and the number typed in it', async () => {
      const s = await open(EffectSaveSheet, effectSave());
      await s.click('Digitar o resultado');
      await s.type('14');
      await s.arrive([effectSave(), next()]);
      expect(close).not.toHaveBeenCalled();
      expect(s.input().value).toBe('14');
    });

    it('stays while its call is in the air', async () => {
      effects.rollEffectSave.mockImplementation(inAir);
      const s = await open(EffectSaveSheet, effectSave());
      await s.click('Rolar no app');
      await s.arrive([next()]);
      expect(close).not.toHaveBeenCalled();
    });

    it('stays while the roll is held for a question', async () => {
      const offer = { ...heldLucky(), kind: HeldRollKind.EFFECT_SAVE };
      effects.rollEffectSave.mockImplementation(async () => ({
        encounter: combat([effectSave()]),
        held: offer,
      }));
      const s = await open(EffectSaveSheet, effectSave());
      await s.click('Rolar no app');
      await s.arrive([effectSave(), next()]);
      expect(close).not.toHaveBeenCalled();
    });
  });

  describe("the readied action's sheet, after the use was sent", () => {
    const row = create(ReadiedActionSchema, {
      id: 'r1',
      triggerText: 'Quando o zumbi passar pela porta',
      kind: ReadiedKind.SPELL,
      actionKey: 'spell:magic-missile',
      actionNamePt: 'Mísseis Mágicos',
      targetCombatantId: 'z1',
      slotLevel: 1,
      status: ReadiedStatus.WAITING,
    } as never);
    const caster = (over: object = {}) => me({ readied: row, ...over });
    const sent = async (answer: () => Promise<unknown>) => {
      api.answerReaction.mockImplementation(answer);
      const s = await open(
        ReadiedWindowSheet,
        readied(),
        {
          readied: row,
          reactorLabel: 'Brisa',
          diceMode: DiceMode.PHYSICAL,
          preference: DicePreference.PHYSICAL,
        },
        caster(),
      );
      for (let i = 0; i < 3; i++) {
        (s.el.querySelector('button[aria-label^="Pôr um dardo"]') as HTMLButtonElement).click();
        await s.settle();
      }
      (s.el.querySelector('[data-use]') as HTMLButtonElement).click();
      await s.settle();
      return s;
    };

    it('stays while its roll waits for other reactions', async () => {
      const s = await sent(async () => ({
        encounter: combat([readied()], caster()),
        result: { used: false },
      }));
      await s.arrive([readied(), next()], caster());
      expect(close).not.toHaveBeenCalled();
    });

    it('closes once the question it asked was answered elsewhere and left nothing', async () => {
      const held = { ...heldLucky(), kind: HeldRollKind.SPELL_ATTACK };
      const asked = () => caster({ heldRollOffer: held });
      const s = await sent(async () => ({ encounter: combat([], asked()), held }));
      await s.arrive([next()], asked());
      expect(close).not.toHaveBeenCalled();
      await s.arrive([next()], caster());
      expect(close).toHaveBeenCalledTimes(1);
    });
  });

  describe('the sheets of the contests', () => {
    const contests = (over: object = {}) => {
      const facts = new ContestState();
      facts.applyContest(contestView({ id: 'ct1', defenderId: 'me', initiatorId: 'z1', ...over }));
      return facts;
    };

    it('closes a decided contest when another question waits, and says which contest it was', async () => {
      const s = await open(ContestAnswerSheet, shield(), {
        contestId: 'ct1',
        contests: contests({ status: ContestStatus.RESOLVED }),
      });
      await s.arrive([]);
      expect(close).not.toHaveBeenCalled();
      await s.arrive([next()]);
      expect(close).toHaveBeenCalledWith({ contestId: 'ct1' });
    });

    it('keeps an answer not given yet', async () => {
      const s = await open(ContestAnswerSheet, shield(), {
        contestId: 'ct1',
        contests: contests({ youAnswer: true, answerOptions: [skillOption()] }),
      });
      await s.arrive([next()]);
      expect(close).not.toHaveBeenCalled();
    });

    it('holds the screen while it is up', async () => {
      await open(ContestAnswerSheet, shield(), { contestId: 'ct1', contests: contests() });
      expect(state.questions.onScreen()).toBe(true);
    });

    it('closes a Hide whose attempt is made when another question waits', async () => {
      const facts = new ContestState();
      facts.applyAttempt(hideAttempt({ id: 'hd1', status: HideAttemptStatus.APPLIED }));
      const s = await open(HideSheet, shield(), {
        attemptId: 'hd1',
        combatantId: 'me',
        economy: 'Ação',
        contests: facts,
      });
      expect(state.questions.onScreen()).toBe(true);
      await s.arrive([next()]);
      expect(close).toHaveBeenCalledWith({ attemptId: 'hd1' });
    });
  });

  describe('a die that comes with no sheet of its own', () => {
    const die = (kind: HeldRollKind) => ({ ...heldLucky(), holdId: 'other-hold', kind });
    const weapon = () => me({ heldRollOffer: die(HeldRollKind.WEAPON_ATTACK) });

    it('closes a concentration save that still asks', async () => {
      const s = await open(ReactionSheet, concentration());
      await s.arrive([concentration()], weapon());
      expect(close).toHaveBeenCalledTimes(1);
    });

    it('keeps a concentration save while a die that is no weapon attack is held', async () => {
      const s = await open(ReactionSheet, concentration());
      const own = me({ heldRollOffer: die(HeldRollKind.CONCENTRATION_SAVE) });
      await s.arrive([concentration()], own);
      expect(close).not.toHaveBeenCalled();
    });

    it('keeps a reaction that rolls no d20', async () => {
      const s = await open(ReactionSheet, shield());
      await s.arrive([shield()], weapon());
      expect(close).not.toHaveBeenCalled();
    });

    it('closes an effect save that still asks', async () => {
      const s = await open(EffectSaveSheet, effectSave());
      await s.arrive([effectSave()], weapon());
      expect(close).toHaveBeenCalledTimes(1);
    });

    it.each([
      ['closes the window of a readied spell attack', 'spell:guiding-bolt', 1],
      ['keeps the window of a readied spell that is no attack', 'spell:magic-missile', 0],
    ])('%s', async (_, actionKey, closes) => {
      const row = create(ReadiedActionSchema, {
        id: 'r1',
        triggerText: 'Quando o zumbi passar pela porta',
        kind: ReadiedKind.SPELL,
        actionKey,
        actionNamePt: 'Magia',
        targetCombatantId: 'z1',
        slotLevel: 1,
        status: ReadiedStatus.WAITING,
      } as never);
      const window = readied();
      const s = await open(
        ReadiedWindowSheet,
        window,
        { readied: row, reactorLabel: 'Brisa', asking: new ReleaseAsking(row, window) },
        me({ readied: row }),
      );
      state.readiedAttackSpell.set('spell:guiding-bolt');
      await s.arrive(
        [window],
        me({ readied: row, heldRollOffer: die(HeldRollKind.WEAPON_ATTACK) }),
      );
      expect(close).toHaveBeenCalledTimes(closes);
    });
  });
});
