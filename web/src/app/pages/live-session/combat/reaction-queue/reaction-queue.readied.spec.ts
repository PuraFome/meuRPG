import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';

import {
  AreaPlacement,
  AttackOutcome,
  AttackTargetsSchema,
  CombatantKind,
  GetTurnOptionsResponseSchema,
  PendingDamageSchema,
  PendingDamageStatus,
  ReactionBusy,
  ReactionKind,
  ReactionWaitSchema,
  ReadiedActionSchema,
  ReadiedKind,
  ReadiedStatus,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import {
  AttackKind,
  AttackOptionSchema,
  SpellDetailsSchema,
  SpellHitPointEffectKind,
  TurnOptionsSchema,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter, reactionWindow } from '../../../../core/combat/combat-testing';
import { EffectsClient } from '../../../../core/effects/effects-client';
import { ReactionQueue } from './reaction-queue';

const plain = (text: string | null | undefined) =>
  (text ?? '').replace(/ /g, ' ').replace(/\s+/g, ' ').trim();

const held = (over: Record<string, unknown> = {}) =>
  create(ReadiedActionSchema, {
    id: 'r1',
    triggerText: 'Quando o zumbi passar pela porta',
    kind: ReadiedKind.ATTACK,
    actionKey: 'equipment:longsword',
    actionNamePt: 'Espada longa',
    targetCombatantId: 'z1',
    status: ReadiedStatus.WAITING,
    ...over,
  } as never);

describe("ReactionQueue, a readied action's window (#582, board 582-05)", () => {
  const turnOptions = vi.fn();
  const api = { answerReaction: vi.fn(), turnOptions };

  function setup(
    row: Record<string, unknown> = {},
    window: Record<string, unknown> = {},
    wait = false,
    spellTargets: Record<string, unknown>[] = [],
    extra: {
      rollMode?: RollMode;
      warns?: boolean;
    } = {},
  ) {
    turnOptions.mockReset().mockResolvedValue(
      create(GetTurnOptionsResponseSchema, {
        options: create(TurnOptionsSchema, {
          attacks: [
            create(AttackOptionSchema, {
              enabled: true,
              attack: {
                key: 'equipment:longsword',
                kind: AttackKind.WEAPON,
                melee: true,
                rangeFt: 5,
                attackBonus: 6,
              },
            } as never),
          ],
        }),
        spellTargets: spellTargets.map((t) => create(SpellTargetsSchema, t as never)),
        attackTargets: [
          create(AttackTargetsSchema, {
            attackKey: 'equipment:longsword',
            targets: [
              create(TargetInReachSchema, {
                combatantId: 'z1',
                label: 'Zumbi 1',
                distanceFt: 5,
                rollMode: extra.rollMode,
              }),
            ],
          }),
        ],
      }),
    );
    api.answerReaction.mockReset().mockImplementation(async () => ({
      encounter: encounter({ revision: 9 } as never),
      result: undefined,
    }));
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient(api) },
        { provide: EffectsClient, useValue: { rollEffectSave: vi.fn() } },
        {
          provide: SpellCatalog,
          useValue: {
            details: async (_c: string, key: string) =>
              key === 'spell:sleep'
                ? create(SpellDetailsSchema, {
                    spell: { key, level: 1 },
                    hitPointEffect: {
                      kind: SpellHitPointEffectKind.POOL,
                      poolDiceCount: 5,
                      poolDiceSides: 8,
                      poolDicePerLevel: 2,
                    },
                  } as never)
                : create(SpellDetailsSchema, { spell: { key, level: 1 } } as never),
          },
        },
        ...(extra.warns
          ? [
              {
                // The master-warning confirmation: the answer is sent again with the rules it confirmed.
                provide: MasterWarning,
                useValue: {
                  send: (
                    _subject: unknown,
                    key: string,
                    call: (rules: string[] | undefined, key: string) => Promise<unknown>,
                  ) => call(['RULE_X'], key),
                },
              },
            ]
          : []),
      ],
    });
    const fixture = TestBed.createComponent(ReactionQueue);
    fixture.componentRef.setInput(
      'encounter',
      encounter({
        combatants: [
          combatant({ id: 'tor', label: 'Tor', kind: CombatantKind.PLAYER, readied: held(row) }),
          combatant({ id: 'z1', label: 'Zumbi 1' }),
        ],
        reactionWindows: [
          reactionWindow({
            id: 'w1',
            kind: ReactionKind.READIED,
            groupId: 'fire-1',
            reactorId: 'tor',
            reactorLabel: 'Tor',
            reactorIsPlayer: true,
            answerNow: true,
            ...window,
          } as never),
        ],
        reactionWait: wait
          ? create(ReactionWaitSchema, {
              titlePt: 'Esperando o mestre',
              detailPt: 'Um ataque preparado espera outras reações',
            })
          : undefined,
      } as never),
    );
    fixture.componentRef.setInput('campaignId', 'camp');
    fixture.componentRef.setInput('state', new CombatState());
    fixture.detectChanges();
    return { fixture, el: fixture.nativeElement as HTMLElement };
  }
  const buttons = (el: HTMLElement) =>
    Array.from(el.querySelectorAll<HTMLButtonElement>('.btns button'));
  async function settle(fixture: { whenStable(): Promise<unknown>; detectChanges(): void }) {
    await fixture.whenStable();
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  }
  const step = (el: HTMLElement) => el.querySelector('[data-testid=master-step]') as HTMLElement;
  const stepButton = (el: HTMLElement, text: string) =>
    Array.from(el.querySelectorAll<HTMLButtonElement>('[data-testid=master-step] button')).find(
      (b) => plain(b.textContent).endsWith(text),
    )!;
  function typeInto(el: HTMLElement, index: number, value: string) {
    const field = step(el).querySelectorAll('input')[index];
    field.value = value;
    field.dispatchEvent(new Event('input'));
  }

  it('reads what it holds and the trigger, who it waits for, and "Deixar passar" first', async () => {
    const { fixture, el } = setup();
    await fixture.whenStable();
    fixture.detectChanges();
    const row = el.querySelector('.row') as HTMLElement;
    expect(plain(row.querySelector('.row__desc')?.textContent)).toBe(
      'Ação preparada: Espada longa no Zumbi 1 · “Quando o zumbi passar pela porta”',
    );
    expect(plain(row.querySelector('.row__status')?.textContent)).toMatch(
      /^hourglass_top Esperando Tor/,
    );
    expect(buttons(el).map((b) => plain(b.textContent))).toEqual([
      'Deixar passar',
      'Atacar por Tor',
    ]);
    expect(buttons(el).every((b) => !b.classList.contains('btn--off'))).toBe(true);
  });

  it('answers a readied attack with the dice of the app, and the pass with nothing', async () => {
    const { fixture, el } = setup();
    await fixture.whenStable();
    fixture.detectChanges();
    buttons(el)[1].click();
    await settle(fixture);
    stepButton(el, 'Rolar no app').click();
    await fixture.whenStable();
    expect(api.answerReaction).toHaveBeenCalledWith(
      'camp',
      'enc',
      'w1',
      { use: true, creatureIds: ['z1'], die: { inApp: true } },
      expect.any(String),
    );
    api.answerReaction.mockClear();
    await settle(fixture);
    buttons(el)[0].click();
    await fixture.whenStable();
    expect(api.answerReaction).toHaveBeenCalledWith(
      'camp',
      'enc',
      'w1',
      { use: false },
      expect.any(String),
    );
  });

  it('says the wait the server writes while another window holds the roll, with both buttons off', () => {
    const { el } = setup({}, { answerNow: false }, true);
    expect(plain(el.querySelector('.row')?.textContent)).toContain(
      'Esperando o mestre · Um ataque preparado espera outras reações',
    );
    expect(buttons(el).every((b) => b.classList.contains('btn--off'))).toBe(true);
  });

  it('asks the master who a readied attack is aimed at when the trigger named no one, and keeps it off until he picks', async () => {
    const { fixture, el } = setup({ targetCombatantId: '' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(plain(el.querySelector('legend')?.textContent)).toBe('Em quem · 1 criatura ao alcance');
    expect(buttons(el)[1].classList.contains('btn--off')).toBe(true);
    buttons(el)[1].click();
    await fixture.whenStable();
    expect(api.answerReaction).not.toHaveBeenCalled();
    (el.querySelector('input[type=radio]') as HTMLInputElement).click();
    fixture.detectChanges();
    expect(buttons(el)[1].classList.contains('btn--off')).toBe(false);
    buttons(el)[1].click();
    await settle(fixture);
    stepButton(el, 'Rolar no app').click();
    await fixture.whenStable();
    expect(api.answerReaction).toHaveBeenCalledWith(
      'camp',
      'enc',
      'w1',
      { use: true, creatureIds: ['z1'], die: { inApp: true } },
      expect.any(String),
    );
  });

  it('releases a readied spell for the player from the queue, with the creature the master picks', async () => {
    const { fixture, el } = setup({
      kind: ReadiedKind.SPELL,
      actionKey: 'spell:magic-missile',
      actionNamePt: 'Mísseis Mágicos',
      targetCombatantId: '',
    });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(buttons(el).map((b) => plain(b.textContent))).toEqual([
      'Deixar passar',
      'Soltar por Tor',
    ]);
    expect(el.querySelector('.row__status[id$="-off"]')).toBeNull();
    expect(buttons(el)[1].classList.contains('btn--off')).toBe(false);
    (el.querySelector('input[type=radio]') as HTMLInputElement).click();
    fixture.detectChanges();
    buttons(el)[1].click();
    await fixture.whenStable();
    expect(api.answerReaction).toHaveBeenCalledWith(
      'camp',
      'enc',
      'w1',
      { use: true, creatureIds: ['tor'], die: { inApp: true } },
      expect.any(String),
    );
  });

  it('opens the map for a held move with "Mover por Tor", and answers nothing', async () => {
    const { fixture, el } = setup({ kind: ReadiedKind.MOVE, moveFt: 25, actionNamePt: '' });
    const asked = vi.fn();
    fixture.componentInstance.release.subscribe(asked);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(buttons(el).map((b) => plain(b.textContent))).toEqual([
      'Deixar passar',
      'Mover por Tor',
    ]);
    expect(plain(el.querySelector('.row')?.textContent)).not.toContain('Mover é pelo mapa');
    expect(buttons(el)[1].classList.contains('btn--off')).toBe(false);
    buttons(el)[1].click();
    await fixture.whenStable();
    expect(asked).toHaveBeenCalledWith(expect.objectContaining({ plan: null }));
    expect(asked.mock.calls[0][0].window.id).toBe('w1');
    expect(api.answerReaction).not.toHaveBeenCalled();
  });

  it('opens the map for a held spell that needs it with "Soltar por Tor", handing the plan', async () => {
    const { fixture, el } = setup(
      {
        kind: ReadiedKind.SPELL,
        actionKey: 'spell:fireball',
        actionNamePt: 'Bola de Fogo',
        targetCombatantId: '',
      },
      {},
      false,
      [{ spellKey: 'spell:fireball', placement: AreaPlacement.POINT }],
    );
    const asked = vi.fn();
    fixture.componentInstance.release.subscribe(asked);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(buttons(el).map((b) => plain(b.textContent))).toEqual([
      'Deixar passar',
      'Soltar por Tor',
    ]);
    buttons(el)[1].click();
    await fixture.whenStable();
    expect(asked).toHaveBeenCalledWith(
      expect.objectContaining({ plan: expect.objectContaining({ onMap: true }) }),
    );
    expect(api.answerReaction).not.toHaveBeenCalled();
  });

  it('says only "Esperando Tor" when the mark is a player choosing targets, not a map release', () => {
    const { fixture, el } = setup({}, { rolling: true });
    fixture.componentRef.setInput('autoLeft', { w1: 108 });
    fixture.detectChanges();
    expect(plain(el.querySelector('[data-testid=readied-wait]')?.textContent)).toBe(
      'hourglass_top Esperando Tor · passa sozinho em 1 min 48 s',
    );
  });

  it('says "No mapa · passa sozinho em ..." while the player is on the map, and "Esperando Tor" when back (857-08)', async () => {
    const left = { w1: 108 };
    const move = { kind: ReadiedKind.MOVE, moveFt: 25, actionNamePt: '' };
    const { fixture, el } = setup(move, { rolling: true });
    fixture.componentRef.setInput('autoLeft', left);
    fixture.detectChanges();
    expect(plain(el.querySelector('[data-testid=readied-wait]')?.textContent)).toContain(
      'location_on No mapa · passa sozinho em 1 min 48 s',
    );
    fixture.componentRef.setInput('autoLeft', { w1: 72 });
    const back = setup(move, { rolling: false });
    back.fixture.componentRef.setInput('autoLeft', { w1: 72 });
    back.fixture.detectChanges();
    expect(plain(back.el.querySelector('[data-testid=readied-wait]')?.textContent)).toBe(
      'hourglass_top Esperando Tor · passa sozinho em 1 min 12 s',
    );
    expect(back.el.querySelector('[data-testid=readied-wait]')?.classList).toContain(
      'row__status--wait',
    );
  });

  describe('the step where the master rolls for the player (#938, boards 938-05 and 938-06)', () => {
    async function open(
      row: Record<string, unknown> = {},
      spellTargets: Record<string, unknown>[] = [],
      extra: { rollMode?: RollMode; warns?: boolean } = {},
      label = 'Atacar por Tor',
    ) {
      const s = setup(row, {}, false, spellTargets, extra);
      await settle(s.fixture);
      buttons(s.el)
        .find((b) => plain(b.textContent) === label)!
        .click();
      await settle(s.fixture);
      return s;
    }
    const sent = () => api.answerReaction.mock.calls[0]?.[3];
    async function typeD20(s: Awaited<ReturnType<typeof open>>, face: string) {
      stepButton(s.el, 'Digitar por Tor').click();
      await settle(s.fixture);
      typeInto(s.el, 0, face);
      await settle(s.fixture);
    }

    it('opens in the row with the two ways and "Voltar", no filled button, and sends nothing', async () => {
      const { el } = await open();
      expect(plain(step(el).textContent)).toContain('Role 1d20 para Espada longa (+6)');
      expect(
        Array.from(step(el).querySelectorAll('button')).map((b) => plain(b.textContent)),
      ).toEqual(['casinoRolar no app', 'Digitar por Tor', 'arrow_backVoltar']);
      expect(
        el.querySelectorAll('[data-testid=master-step] .mat-mdc-unelevated-button'),
      ).toHaveLength(0);
      expect(plain(el.textContent)).toContain('Você responde por Tor · o relógio espera');
      expect(plain(el.textContent)).toContain(
        'Tor ainda pode responder no próprio aparelho: vale a primeira resposta.',
      );
      expect(api.answerReaction).not.toHaveBeenCalled();
    });

    it('closes with "Voltar", back to the two answers, and sends nothing', async () => {
      const s = await open();
      stepButton(s.el, 'Voltar').click();
      await settle(s.fixture);
      expect(step(s.el)).toBeNull();
      expect(plain(s.el.textContent)).not.toContain('o relógio espera');
      expect(api.answerReaction).not.toHaveBeenCalled();
    });

    it('takes the d20 the master types, with no total box, and sends it', async () => {
      const s = await open();
      await typeD20(s, '14');
      expect(plain(step(s.el).textContent)).toContain(
        'Digite o número que saiu no d20 de Tor (1 a 20).',
      );
      expect(plain(step(s.el).textContent)).toContain('+ 6 de bônus');
      stepButton(s.el, 'Confirmar 14').click();
      await settle(s.fixture);
      expect(sent()).toEqual({ use: true, creatureIds: ['z1'], die: { typed: 14 } });
    });

    it('sends the typed number again with the master-warning confirmation', async () => {
      const s = await open({}, [], { warns: true });
      await typeD20(s, '14');
      stepButton(s.el, 'Confirmar 14').click();
      await settle(s.fixture);
      expect(sent()).toEqual({
        use: true,
        creatureIds: ['z1'],
        die: { typed: 14 },
        confirmedRules: ['RULE_X'],
      });
    });

    it('takes the two d20 of disadvantage', async () => {
      const s = await open({}, [], { rollMode: RollMode.DISADVANTAGE });
      expect(plain(step(s.el).textContent)).toContain('Role 2d20 para Espada longa (+6)');
      stepButton(s.el, 'Digitar por Tor').click();
      await settle(s.fixture);
      typeInto(s.el, 0, '19');
      typeInto(s.el, 1, '8');
      await settle(s.fixture);
      stepButton(s.el, 'Confirmar').click();
      await settle(s.fixture);
      expect(sent()).toEqual({ use: true, creatureIds: ['z1'], die: { d20Faces: [19, 8] } });
    });

    it('takes the sum of a held Sono', async () => {
      const s = await open(
        {
          kind: ReadiedKind.SPELL,
          actionKey: 'spell:sleep',
          actionNamePt: 'Sono',
          slotLevel: 1,
          targetCombatantId: '',
        },
        [{ spellKey: 'spell:sleep', maxTargets: 0, targets: [] }],
        {},
        'Soltar por Tor',
      );
      stepButton(s.el, 'Digitar por Tor').click();
      await settle(s.fixture);
      expect(plain(step(s.el).textContent)).toContain('Role 5d8 para Sono: some os dados');
      typeInto(s.el, 0, '23');
      await settle(s.fixture);
      stepButton(s.el, 'Confirmar 23').click();
      await settle(s.fixture);
      expect(sent().die).toEqual({ poolSum: 23 });
    });

    it('takes a d20 for each ray of a held Raio Ardente', async () => {
      const s = setup(
        {
          kind: ReadiedKind.SPELL,
          actionKey: 'spell:scorching-ray',
          actionNamePt: 'Raio Ardente',
          slotLevel: 2,
        },
        {},
        false,
        [
          {
            spellKey: 'spell:scorching-ray',
            maxTargets: 3,
            darts: [{ slotLevel: 2, darts: 3 }],
            targets: [{ combatantId: 'z1', label: 'Zumbi 1' }],
          },
        ],
      );
      await settle(s.fixture);
      for (let i = 0; i < 3; i++) {
        (s.el.querySelector('button[aria-label^="Pôr um raio"]') as HTMLButtonElement).click();
        await settle(s.fixture);
      }
      buttons(s.el)[1].click();
      await settle(s.fixture);
      stepButton(s.el, 'Digitar por Tor').click();
      await settle(s.fixture);
      for (const [i, face] of ['15', '4', '18'].entries()) {
        typeInto(s.el, i, face);
      }
      await settle(s.fixture);
      stepButton(s.el, 'Confirmar os 3 raios').click();
      await settle(s.fixture);
      expect(sent().die).toEqual({ rays: [[15], [4], [18]] });
    });

    it('closes with the sentence of the window when the player answers it first', async () => {
      const s = await open();
      await typeD20(s, '14');
      s.fixture.componentRef.setInput(
        'encounter',
        encounter({
          revision: 2,
          combatants: [
            combatant({ id: 'tor', label: 'Tor', kind: CombatantKind.PLAYER, reactionUsed: true }),
          ],
          reactionWindows: [],
        } as never),
      );
      await settle(s.fixture);
      expect(step(s.el).querySelectorAll('input')).toHaveLength(0);
      expect(plain(s.el.textContent)).toContain('A janela fechou e a reação de Tor foi usada.');
      expect(api.answerReaction).not.toHaveBeenCalled();
      stepButton(s.el, 'Fechar').click();
      await settle(s.fixture);
      expect(step(s.el)).toBeNull();
    });

    it('asks the damage of a hit in the same row, once the window is gone', async () => {
      const s = await open();
      api.answerReaction.mockImplementation(async () => ({
        encounter: encounter({ revision: 5, reactionWindows: [], combatants: [] } as never),
        result: { used: true },
        attackRoll: { outcome: AttackOutcome.HIT, d20: { total: 20, faces: [14], modifier: 6 } },
        pendingDamage: create(PendingDamageSchema, {
          id: 'p1',
          attackerId: 'tor',
          targetId: 'z1',
          attackKey: 'equipment:longsword',
          status: PendingDamageStatus.AWAITING_ROLL,
        } as never),
      }));
      await typeD20(s, '14');
      stepButton(s.el, 'Confirmar 14').click();
      await settle(s.fixture);
      expect(plain(step(s.el).textContent)).toContain('Acertou: role o dano.');
      expect(
        s.el.querySelectorAll('.mat-mdc-unelevated-button:not(.pick__main--quiet)'),
      ).toHaveLength(0);
    });

    it('says who rolls while the player types, in the place of "No mapa"', async () => {
      const { fixture, el } = setup({}, { rolling: true, busy: ReactionBusy.DICE });
      await settle(fixture);
      fixture.componentRef.setInput('autoLeft', { w1: 91 });
      fixture.detectChanges();
      expect(plain(el.querySelector('[data-testid=readied-wait]')?.textContent)).toBe(
        'casino Tor rola o dado · passa sozinho em 1 min 31 s',
      );
      expect(buttons(el).every((b) => !b.classList.contains('btn--off'))).toBe(true);
    });
  });
});
