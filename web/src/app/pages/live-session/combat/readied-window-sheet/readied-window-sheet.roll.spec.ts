import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { Code, ConnectError } from '@connectrpc/connect';
import { timestampFromMs } from '@bufbuild/protobuf/wkt';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackOutcome,
  AttackRollSchema,
  AttackTargetsSchema,
  CombatantState,
  GetTurnOptionsResponseSchema,
  PendingDamageSchema,
  PendingDamageStatus,
  ReactionBusy,
  ReactionKind,
  ReadiedActionSchema,
  ReadiedKind,
  ReadiedStatus,
  SpellCastSchema,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  EffectModifierKind,
  EffectRollKind,
  LastingEffectSchema,
} from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import { AdvantageSourceSchema, RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import {
  AttackKind,
  AttackOptionSchema,
  SpellDetailsSchema,
  SpellHitPointEffectKind,
  TurnOptionsSchema,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { MasterRule } from '../../../../../gen/meurpg/play/v1/rule_warning_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState as State } from '../../../../core/combat/combat-state';
import { combatant, encounter, reactionWindow } from '../../../../core/combat/combat-testing';
import { answerWarnings, warningError } from '../../../../shared/rule-warning/rule-warning-testing';
import { nextTurn } from '../../../../../test-settle';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { ReadiedWindowSheet, type ReadiedWindowSheetData } from './readied-window-sheet';

const flat = (n: Element | null | undefined) =>
  n?.textContent
    ?.replace(/\s+/g, ' ')
    .replace(/\u00a0/g, ' ')
    .trim() ?? '';

const window = reactionWindow({
  id: 'w1',
  kind: ReactionKind.READIED,
  reactorId: 'tor',
  reactorLabel: 'Tor',
  reactorIsPlayer: true,
  forYou: true,
} as never);

const sleep = create(SpellDetailsSchema, {
  spell: { key: 'spell:sleep', level: 1 },
  hitPointEffect: {
    kind: SpellHitPointEffectKind.POOL,
    poolDiceCount: 5,
    poolDiceSides: 8,
    poolDicePerLevel: 2,
  },
} as never);

describe('ReadiedWindowSheet: the roll step of the release (#938, boards 938-01 to 938-07)', () => {
  const answerReaction = vi.fn();
  const markReactionRolling = vi.fn();
  const rollDamage = vi.fn();
  const close = vi.fn();

  interface Opts {
    mode?: DiceMode;
    preference?: DicePreference;
    rollMode?: RollMode;
    sources?: object[];
    row?: Record<string, unknown>;
    window?: Record<string, unknown>;
    spellTargets?: Record<string, unknown>;
    effects?: object[];
  }

  function setup(opts: Opts = {}) {
    const row = create(ReadiedActionSchema, {
      id: 'r1',
      triggerText: 'Quando o zumbi passar pela porta',
      kind: ReadiedKind.ATTACK,
      actionKey: 'equipment:longsword',
      actionNamePt: 'Espada longa',
      targetCombatantId: 'z1',
      status: ReadiedStatus.WAITING,
      ...opts.row,
    } as never);
    const win = { ...window, ...opts.window } as typeof window;
    const state = new State();
    state.apply(
      encounter({
        combatants: [
          combatant({
            id: 'tor',
            label: 'Tor',
            mine: true,
            readied: row,
            effects: (opts.effects ?? []).map((e) => create(LastingEffectSchema, e as never)),
          }),
          combatant({ id: 'z1', label: 'Zumbi 1' }),
        ],
        reactionWindows: [win],
      } as never),
    );
    const data: ReadiedWindowSheetData = {
      campaignId: 'c',
      encounterId: 'enc',
      window: win,
      round: 2,
      readied: row,
      reactorLabel: 'Tor',
      state,
      diceMode: opts.mode ?? DiceMode.PHYSICAL,
      preference: opts.preference ?? DicePreference.PHYSICAL,
    };
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close, disableClose: false } },
        { provide: SpellCatalog, useValue: { details: async () => sleep } },
        {
          provide: CombatClient,
          useValue: fakeCombatClient({
            answerReaction,
            markReactionRolling,
            rollDamage,
            turnOptions: async () =>
              create(GetTurnOptionsResponseSchema, {
                options: create(TurnOptionsSchema, {
                  attacks: [
                    create(AttackOptionSchema, {
                      enabled: true,
                      attack: {
                        key: 'equipment:longsword',
                        namePt: 'Espada longa',
                        kind: AttackKind.WEAPON,
                        melee: true,
                        rangeFt: 5,
                        attackBonus: 6,
                      },
                    } as never),
                  ],
                }),
                spellTargets: opts.spellTargets
                  ? [create(SpellTargetsSchema, opts.spellTargets as never)]
                  : [],
                attackTargets: [
                  create(AttackTargetsSchema, {
                    attackKey: 'equipment:longsword',
                    targets: [
                      create(TargetInReachSchema, {
                        combatantId: 'z1',
                        label: 'Zumbi 1',
                        state: CombatantState.UNHURT,
                        distanceFt: 5,
                        rollMode: opts.rollMode ?? RollMode.NORMAL,
                        sources: (opts.sources ?? []).map((s) =>
                          create(AdvantageSourceSchema, s as never),
                        ),
                      }),
                    ],
                  }),
                ],
              }),
            moveOptions: async () => ({ movementLeftDft: 300 }),
          }),
        },
      ],
    });
    const fixture = TestBed.createComponent(ReadiedWindowSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const settle = async () => {
      await fixture.whenStable();
      fixture.detectChanges();
    };
    const button = (text: string) =>
      Array.from(el.querySelectorAll('button')).find((b) => flat(b).includes(text))!;
    const field = () =>
      el.querySelector('input[type=number], input[inputmode=numeric]') as HTMLInputElement;
    const type = async (n: string, i = 0) => {
      const f = el.querySelectorAll('[data-roll] input, app-attack-damage-step input')[
        i
      ] as HTMLInputElement;
      f.value = n;
      f.dispatchEvent(new Event('input'));
      await settle();
    };
    return { el, settle, button, state, field, type };
  }

  const marked = (busy: ReactionBusy | undefined, wait: object = {}) =>
    encounter({
      revision: 3,
      combatants: [
        combatant({ id: 'tor', label: 'Tor', mine: true }),
        combatant({ id: 'z1', label: 'Zumbi 1' }),
      ],
      reactionWindows: [
        {
          ...window,
          rolling: busy !== undefined,
          busy,
          waitBeganAt: timestampFromMs(Date.now()),
          ...wait,
        },
      ],
    } as never);

  beforeEach(() => {
    answerReaction.mockReset();
    rollDamage.mockReset();
    markReactionRolling.mockReset();
    markReactionRolling.mockResolvedValue(marked(ReactionBusy.DICE));
    close.mockReset();
  });

  async function toStepTwo(opts: Opts = {}) {
    const s = setup(opts);
    await s.settle();
    s.button('Atacar o Zumbi 1').click();
    await s.settle();
    return s;
  }

  describe('step 2 of a held weapon attack at a table that types its dice', () => {
    it('does not answer on "Atacar": it opens the step, marks the window as the dice and keeps the header', async () => {
      const { el, settle, button, field } = await toStepTwo();
      await settle();
      expect(answerReaction).not.toHaveBeenCalled();
      expect(markReactionRolling).toHaveBeenCalledWith('c', 'enc', 'w1', false, ReactionBusy.DICE);
      expect(flat(el.querySelector('h2'))).toBe('Ação preparada');
      expect(flat(el.querySelector('[data-roll]'))).toContain('Role 1d20 para Espada longa (+6)');
      expect(document.activeElement).toBe(field());
      expect(button('Voltar')).toBeTruthy();
      expect(flat(el.querySelector('[data-testid=readied-clock]'))).toMatch(
        /^Você está rolando: a mesa espera [\w ]+\. Depois disso a reação passa sozinha\.$/,
      );
    });

    it('answers with the number typed, once, on "Confirmar"', async () => {
      answerReaction.mockResolvedValue({
        encounter: encounter({ revision: 5 } as never),
        attackRoll: create(AttackRollSchema, {
          outcome: AttackOutcome.MISS,
          d20: { total: 9 },
        } as never),
      });
      const { settle, button, type } = await toStepTwo();
      await type('14');
      button('Confirmar 14').click();
      await settle();
      expect(answerReaction).toHaveBeenCalledTimes(1);
      expect(answerReaction.mock.calls[0]).toContainEqual(
        expect.objectContaining({ use: true, die: { typed: 14 } }),
      );
    });

    it('says the number is out of range in danger colours and keeps "Confirmar" off', async () => {
      const { el, settle, button, type } = await toStepTwo();
      await type('21');
      await settle();
      expect(flat(el.querySelector('[role=alert]'))).toContain('Digite um número de 1 a 20');
      button('Confirmar').click();
      await settle();
      expect(answerReaction).not.toHaveBeenCalled();
    });

    it('asks the pair of d20 with the mode tag and the sentence of the server, with no mode chooser', async () => {
      const { el } = await toStepTwo({
        rollMode: RollMode.DISADVANTAGE,
        sources: [{ effect: RollMode.DISADVANTAGE, textPt: 'Zumbi a mais de 1,5 m' }],
      });
      expect(flat(el.querySelector('.sources'))).toContain('Desvantagem');
      expect(flat(el.querySelector('.sources'))).toContain('Zumbi a mais de 1,5 m');
      expect(el.querySelector('input[type=radio][name*=mode]')).toBeNull();
      expect(el.querySelectorAll('[data-roll] input[type=number], [data-roll] input').length).toBe(
        2,
      );
    });
  });

  describe("the master's warning over a typed release", () => {
    it('warns first, "Cancelar" keeps what was typed and a yes sends the same face with the rules', async () => {
      const warned = warningError([MasterRule.REACH]);
      answerReaction
        .mockRejectedValueOnce(warned)
        .mockRejectedValueOnce(warned)
        .mockResolvedValue({ encounter: encounter({ revision: 5 } as never) });
      const { el, settle, button, type, field } = await toStepTwo();
      answerWarnings(false, true);
      await type('14');

      button('Confirmar 14').click();
      await nextTurn();
      await settle();
      expect(answerReaction).toHaveBeenCalledTimes(1);
      expect(field().value).toBe('14');
      expect(el.querySelector('[role=alert]')).toBeNull();

      button('Confirmar 14').click();
      await nextTurn();
      await settle();
      expect(answerReaction).toHaveBeenCalledTimes(3);
      const [asked, sent] = [answerReaction.mock.calls[1], answerReaction.mock.calls[2]];
      expect(sent[3]).toEqual({ ...asked[3], confirmedRules: [MasterRule.REACH] });
      expect(sent[3]).toEqual(expect.objectContaining({ die: { typed: 14 } }));
    });
  });

  describe('"Voltar"', () => {
    it('returns to step 1 with the pick kept, sends nothing, takes the mark off and puts the focus on the use button', async () => {
      const { el, settle, button } = await toStepTwo();
      markReactionRolling.mockResolvedValue(marked(undefined));
      button('Voltar').click();
      await settle();
      expect(answerReaction).not.toHaveBeenCalled();
      expect(markReactionRolling).toHaveBeenLastCalledWith('c', 'enc', 'w1', true);
      expect(el.querySelector('[data-roll]')).toBeNull();
      expect(flat(el.querySelector('input[type=radio]:checked')?.closest('label'))).toContain(
        'Zumbi 1',
      );
      expect(flat(document.activeElement)).toContain('Atacar o Zumbi 1');
    });

    it('does not restart the one wait: the second visit to step 2 marks again but the clock goes on from the first mark', async () => {
      const first = { waitBeganAt: timestampFromMs(Date.now() - 48_000), waitedMs: 48_000n };
      // The server keeps the first mark's time, whatever marks come after it.
      markReactionRolling.mockImplementation(async (_c, _e, _w, clear?: boolean) =>
        marked(clear ? undefined : ReactionBusy.DICE, first),
      );
      const { el, settle, button } = await toStepTwo({ window: first });
      expect(flat(el.querySelector('[data-testid=readied-clock]'))).toMatch(
        /1 min 1\d s|1 min 2\d s/,
      );
      button('Voltar').click();
      await settle();
      button('Atacar o Zumbi 1').click();
      await settle();
      expect(flat(el.querySelector('[data-testid=readied-clock]'))).toMatch(/1 min \d+ s/);
    });
  });

  describe('the sheet of the second device', () => {
    it('stays on step 1 and says the player is rolling on another device', async () => {
      const { el, settle } = setup({
        window: {
          rolling: true,
          busy: ReactionBusy.DICE,
          waitBeganAt: timestampFromMs(Date.now() - 29_000),
          waitedMs: 29_000n,
        },
      });
      await settle();
      expect(flat(el.querySelector('[data-testid=readied-clock]'))).toMatch(
        /^Você está rolando em outro aparelho\. Passa sozinho em 1 min \d+ s\.$/,
      );
      expect(el.querySelector('[data-roll]')).toBeNull();
      expect(markReactionRolling).not.toHaveBeenCalled();
    });
  });

  describe('the states', () => {
    it('says the window is gone when the 120 s end while the player types, sends nothing and offers "Fechar"', async () => {
      const { el, settle, button, state } = await toStepTwo();
      state.apply(
        encounter({
          revision: 9,
          combatants: [combatant({ id: 'tor', label: 'Tor', mine: true })],
          reactionWindows: [],
        } as never),
      );
      await settle();
      expect(el.querySelector('[data-testid=readied-gone]')).not.toBeNull();
      expect(answerReaction).not.toHaveBeenCalled();
      expect(button('Fechar')).toBeTruthy();
    });

    it('writes the refusal at the top, keeps the number and leaves both buttons live', async () => {
      answerReaction.mockRejectedValue(
        new ConnectError('A reação já foi usada.', Code.FailedPrecondition),
      );
      const { el, settle, button, type } = await toStepTwo();
      await type('14');
      button('Confirmar 14').click();
      await settle();
      expect(flat(el.querySelector('.body [role=alert]'))).toContain(
        'Não foi possível falar com o servidor agora.',
      );
      expect((el.querySelector('[data-roll] input') as HTMLInputElement).value).toBe('14');
      expect(button('Voltar').disabled).toBe(false);
      expect(button('Confirmar 14').disabled).toBe(false);
    });
  });

  describe('after the answer', () => {
    const hit = () => ({
      encounter: encounter({ revision: 5 } as never),
      attackRoll: create(AttackRollSchema, {
        outcome: AttackOutcome.HIT,
        d20: { total: 17 },
      } as never),
      pendingDamage: create(PendingDamageSchema, {
        id: 'p1',
        attackerId: 'tor',
        targetId: 'z1',
        attackKey: 'equipment:longsword',
        status: PendingDamageStatus.AWAITING_ROLL,
        diceCount: 1,
        diceSides: 8,
        bonus: 3,
      } as never),
    });

    it('shows the result in the same sheet, asks the damage on a hit, and drops the clock and "Voltar"', async () => {
      answerReaction.mockResolvedValue(hit());
      const { el, settle, button, type } = await toStepTwo();
      await type('11');
      button('Confirmar 11').click();
      await settle();
      expect(close).not.toHaveBeenCalled();
      expect(el.querySelector('[data-testid=readied-clock]')).toBeNull();
      expect(Array.from(el.querySelectorAll('button')).some((b) => flat(b) === 'Voltar')).toBe(
        false,
      );
      expect(flat(el.querySelector('.body'))).toContain('Acertou');
      expect(document.activeElement).toBe(el.querySelector('h2'));
      // The answer closed the window: the mark has nothing to clear.
      expect(markReactionRolling).toHaveBeenCalledTimes(1);
    });

    it('rolls the damage with RollDamage on the pending damage, and ends on "Voltar à sessão"', async () => {
      answerReaction.mockResolvedValue(hit());
      rollDamage.mockResolvedValue({
        encounter: encounter({ revision: 6 } as never),
        pending: create(PendingDamageSchema, {
          id: 'p1',
          status: PendingDamageStatus.APPLIED,
        } as never),
      });
      const { el, settle, button, type } = await toStepTwo();
      await type('11');
      button('Confirmar 11').click();
      await settle();
      expect(flat(el.querySelector('.body'))).toContain('Acertou: role o dano.');
      expect(flat(el.querySelector('.body'))).toContain('Role 1d8 para o dano');
      expect(flat(el.querySelector('app-sheet-frame'))).toContain(
        'O ataque já saiu e a reação foi usada. O dano não tem relógio.',
      );
      await type('5');
      button('Confirmar 8').click();
      await settle();
      expect(rollDamage).toHaveBeenCalledTimes(1);
      expect(rollDamage.mock.calls[0]).toContain('p1');
      expect(button('Voltar à sessão')).toBeTruthy();
    });

    it('ends a miss on "Voltar à sessão", which closes the sheet', async () => {
      answerReaction.mockResolvedValue({
        encounter: encounter({ revision: 5 } as never),
        attackRoll: create(AttackRollSchema, {
          outcome: AttackOutcome.MISS,
          d20: { total: 4 },
        } as never),
      });
      const { settle, button, type } = await toStepTwo();
      await type('3');
      button('Confirmar 3').click();
      await settle();
      button('Voltar à sessão').click();
      expect(close).toHaveBeenCalled();
    });
  });

  describe("an effect's die (board 938-06, card 7)", () => {
    const blessing = {
      id: 'e1',
      sourceNamePt: 'Bênção',
      modifiers: [
        {
          kind: EffectModifierKind.ROLL_DIE,
          die: 4,
          sign: 1,
          appliesTo: [EffectRollKind.ATTACK],
        },
      ],
    };

    it('asks the d4 above the d20, puts the total on the button and sends both faces', async () => {
      answerReaction.mockResolvedValue({ encounter: encounter({ revision: 5 } as never) });
      const { el, settle, button, type } = await toStepTwo({ effects: [blessing] });
      expect(flat(el.querySelector('[data-roll]'))).toContain('Resultado do d4 (Bênção)');
      await type('3', 0);
      await type('14', 1);
      button('Confirmar 23').click();
      await settle();
      expect(answerReaction.mock.calls[0]).toContainEqual(
        expect.objectContaining({ die: { typed: 14 }, extraDieFaces: [3] }),
      );
    });

    it('asks the die only after the server refuses the roll for it, with no name, and sends it then', async () => {
      answerReaction.mockRejectedValueOnce(
        new ConnectError('the roll takes 1 more die(s): type their faces', Code.InvalidArgument),
      );
      answerReaction.mockResolvedValue({ encounter: encounter({ revision: 5 } as never) });
      const { el, settle, button, type } = await toStepTwo();
      expect(el.querySelector('app-extra-dice')).toBeNull();
      await type('14');
      button('Confirmar 14').click();
      await settle();
      expect(flat(el.querySelector('.body [role=alert]'))).toContain(
        'Esta rolagem leva mais um d4: role-o e digite o resultado.',
      );
      expect(flat(el.querySelector('app-extra-dice'))).not.toContain('Bênção');
      await type('2', 0);
      button('Confirmar 22').click();
      await settle();
      expect(answerReaction.mock.calls[1]).toContainEqual(
        expect.objectContaining({ die: { typed: 14 }, extraDieFaces: [2] }),
      );
    });
  });

  describe('a held Raio Ardente (board 938-06, card 6)', () => {
    const raysRow = {
      kind: ReadiedKind.SPELL,
      actionKey: 'spell:scorching-ray',
      actionNamePt: 'Raio Ardente',
      targetCombatantId: 'z1',
      slotLevel: 2,
    };
    const opts = {
      row: raysRow,
      spellTargets: {
        spellKey: 'spell:scorching-ray',
        maxTargets: 3,
        darts: [{ slotLevel: 2, darts: 3 }],
        targets: [{ combatantId: 'z1', label: 'Zumbi 1' }],
      },
    };

    async function toRays(extra: Opts = {}) {
      const s = setup({ ...opts, ...extra });
      await s.settle();
      // The three rays on the one creature of the list.
      const plus = () =>
        Array.from(s.el.querySelectorAll('button')).find((b) =>
          b.getAttribute('aria-label')?.startsWith('Pôr um raio'),
        )!;
      for (let i = 0; i < 3; i++) {
        plus().click();
        await s.settle();
      }
      s.button('Soltar').click();
      await s.settle();
      return s;
    }

    async function typeRays(s: Awaited<ReturnType<typeof toRays>>, faces: string[]) {
      for (const [i, face] of faces.entries()) {
        await s.type(face, i);
      }
    }

    it('asks one d20 for each ray, holds the button until every one is typed, and sends them in order', async () => {
      answerReaction.mockResolvedValue({ encounter: encounter({ revision: 5 } as never) });
      const s = await toRays();
      const step = () => flat(s.el.querySelector('[data-roll]'));
      expect(step()).toContain('3 raios no Zumbi 1');
      expect(step()).toContain('Role 3d20 para Raio Ardente');
      expect(step()).toContain('Faltam o d20 do raio 1, o do raio 2 e o do raio 3.');
      await typeRays(s, ['15', '4']);
      expect(step()).toContain('Falta o d20 do raio 3.');
      s.button('Confirmar os 3 raios').click();
      await s.settle();
      expect(answerReaction).not.toHaveBeenCalled();
      await s.type('18', 2);
      s.button('Confirmar os 3 raios').click();
      await s.settle();
      expect(answerReaction.mock.calls[0]).toContainEqual(
        expect.objectContaining({ die: { rays: [[15], [4], [18]] } }),
      );
    });

    it('keeps the refusal and the pairs it asked after the combat is read again', async () => {
      answerReaction.mockRejectedValue(
        new ConnectError('ray_rolls[1]: the roll takes 2 d20', Code.InvalidArgument),
      );
      const s = await toRays();
      await typeRays(s, ['15', '4', '18']);
      s.button('Confirmar os 3 raios').click();
      await s.settle();
      const sentence = 'Os raios 2 e 3 levam dois d20 cada: digite os dois de cada um.';
      expect(flat(s.el.querySelector('[data-roll] [role=alert]'))).toContain(sentence);
      s.state.apply({ ...s.state.encounter()!, revision: 40 });
      await s.settle();
      expect(flat(s.el.querySelector('[data-roll] [role=alert]'))).toContain(sentence);
      expect(s.el.querySelectorAll('[data-roll] input').length).toBe(5);
    });

    it('asks each hit ray its damage after the answer, then ends on "Voltar à sessão"', async () => {
      const pending = (id: string, status: PendingDamageStatus) =>
        create(PendingDamageSchema, {
          id,
          attackerId: 'tor',
          targetId: 'z1',
          status,
          diceCount: 2,
          diceSides: 6,
        } as never);
      answerReaction.mockResolvedValue({
        encounter: encounter({ revision: 5 } as never),
        cast: create(SpellCastSchema, {
          spellKey: 'spell:scorching-ray',
          targets: [{ combatantId: 'z1', outcome: AttackOutcome.HIT, pendingDamageId: 'p1' }],
          pendingDamages: [pending('p1', PendingDamageStatus.AWAITING_ROLL)],
        } as never),
      });
      rollDamage.mockResolvedValue({
        encounter: encounter({ revision: 6 } as never),
        pending: pending('p1', PendingDamageStatus.APPLIED),
        cast: [],
      });
      const s = await toRays();
      await typeRays(s, ['15', '4', '18']);
      s.button('Confirmar os 3 raios').click();
      await s.settle();
      expect(flat(s.el.querySelector('.body'))).toContain('Role 2d6 para o dano');
      const field = s.el.querySelector('app-roll-picker input') as HTMLInputElement;
      field.value = '7';
      field.dispatchEvent(new Event('input'));
      await s.settle();
      s.button('Confirmar 7').click();
      await s.settle();
      expect(rollDamage.mock.calls[0]).toContain('p1');
      expect(s.button('Voltar à sessão')).toBeTruthy();
    });
  });

  describe('a held pool spell in a combat without a map', () => {
    const sleepRow = {
      kind: ReadiedKind.SPELL,
      actionKey: 'spell:sleep',
      actionNamePt: 'Sono',
      targetCombatantId: '',
      slotLevel: 1,
    };

    it('asks the sum of the dice, in the words of the pool', async () => {
      const s = setup({
        row: sleepRow,
        spellTargets: { spellKey: 'spell:sleep', maxTargets: 0, targets: [] },
      });
      await s.settle();
      s.button('Soltar').click();
      await s.settle();
      expect(flat(s.el.querySelector('[data-roll]'))).toContain(
        'Role 5d8 para Sono: some os dados',
      );
      expect(answerReaction).not.toHaveBeenCalled();
    });
  });

  it('answers at once at a table where the app rolls', async () => {
    answerReaction.mockResolvedValue({ encounter: encounter({ revision: 5 } as never) });
    const { settle, button, el } = setup({ mode: DiceMode.APP, preference: DicePreference.APP });
    await settle();
    button('Atacar o Zumbi 1').click();
    await settle();
    expect(answerReaction).toHaveBeenCalledTimes(1);
    expect(el.querySelector('[data-roll]')).toBeNull();
  });

  it('draws the picker with both buttons where the players choose, the preference first', async () => {
    const { el } = await toStepTwo({
      mode: DiceMode.PLAYERS_CHOOSE,
      preference: DicePreference.APP,
    });
    const names = Array.from(el.querySelectorAll('[data-roll] button')).map((b) => flat(b));
    expect(names[0]).toContain('Rolar');
    expect(names.at(-1)).toContain('Voltar');
  });
});
