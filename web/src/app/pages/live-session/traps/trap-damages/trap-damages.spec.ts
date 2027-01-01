import { TestBed } from '@angular/core/testing';
import { Code, ConnectError } from '@connectrpc/connect';
import { create } from '@bufbuild/protobuf';

import { OutsideCastStatus } from '../../../../../gen/meurpg/play/v1/casting_pb';
import { PendingDamageStatus, ReactionKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { DamageStepKind } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { TrapDamageSchema } from '../../../../../gen/meurpg/play/v1/traps_pb';
import { CastingClient } from '../../../../core/casting/casting-client';
import { CombatClient } from '../../../../core/combat/combat-client';
import { TrapsClient } from '../../../../core/traps/traps-client';
import type { VitalsVm } from '../../../../core/play/live-session.types';
import { TrapDamages, parseAmount } from './trap-damages';
import { CombatantKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter, reactionWindow } from '../../../../core/combat/combat-testing';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';

const damage = (extra = {}) =>
  create(TrapDamageSchema, {
    id: 'd1',
    trapName: 'Fosso escondido',
    characterId: 'ct',
    characterName: 'Toren',
    status: PendingDamageStatus.ROLLED,
    amount: 7,
    damageTypePt: 'concussão',
    roll: { diceCount: 2, diceSides: 6, faces: [3, 4], total: 7 },
    ...extra,
  });
const VITALS = [
  {
    characterId: 'ct',
    name: 'Toren',
    hitPointsCurrent: 40,
    hitPointsMax: 40,
    hitPointsTemporary: 0,
  } as VitalsVm,
];

describe('parseAmount', () => {
  it('takes a whole number from 0 to 1000', () => {
    expect(parseAmount('7')).toBe(7);
    expect(parseAmount(' 0 ')).toBe(0);
    expect(parseAmount('1001')).toBeNull();
    expect(parseAmount('x')).toBeNull();
    expect(parseAmount('')).toBeNull();
  });
});

describe('TrapDamages', () => {
  function setup(d = damage(), answer: object = {}) {
    const calls: string[] = [];
    const traps = {
      applyDamage: async (_c: string, id: string, amount?: number) => (
        calls.push(`apply ${id} ${amount}`),
        answer
      ),
      discardDamage: async (_c: string, id: string) => (calls.push(`discard ${id}`), {}),
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: TrapsClient, useValue: traps },
        { provide: CombatClient, useValue: {} },
        {
          provide: CastingClient,
          useValue: {
            list: async () => ({
              active: [{ id: 'cast-1', spellNamePt: 'Bênção', status: OutsideCastStatus.ACTIVE }],
            }),
          },
        },
      ],
    });
    const fixture = TestBed.createComponent(TrapDamages);
    fixture.componentRef.setInput('damages', [d]);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('vitals', VITALS);
    const settled: string[] = [];
    fixture.componentInstance.settled.subscribe((id) => settled.push(id));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const button = (t: string) =>
      Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes(t))!;
    return { fixture, el, calls, settled, button };
  }

  it('says who and how much, with the hit points before and after, and a live region', () => {
    const { el } = setup();
    expect(el.textContent).toContain('Fosso escondido pegou Toren');
    expect(el.textContent).toContain('2d6 (3, 4) = 7 de concussão');
    // Nothing changes this damage: no line of steps.
    expect(el.querySelector('app-damage-breakdown')).toBeNull();
    expect(el.querySelector('.td__hp')?.textContent?.replace(/\s+/g, ' ')).toContain('40 de 40');
    expect(el.querySelector('.td__hp')?.textContent).toContain('33');
    expect(el.querySelector('[aria-live=polite]')?.textContent).toContain('esperando você aplicar');
  });

  it('applies the rolled number, or the one the master typed', async () => {
    const { fixture, el, button, calls, settled } = setup();
    expect(button('Aplicar 7 de dano')).toBeTruthy();
    const input = el.querySelector<HTMLInputElement>('.td__input')!;
    input.value = '3';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    expect(el.querySelector('.td__hp')?.textContent).toContain('37');
    button('Aplicar 3 de dano').click();
    await fixture.whenStable();
    expect(calls).toEqual(['apply d1 3']);
    expect(settled).toEqual(['d1']);
  });

  it.each([
    [0, ''],
    [3, ' (restam 3)'],
  ])(
    "in a combat applies through the combat's own call, and says what the %i temporary points left are",
    async (left, said) => {
      const calls: string[] = [];
      const applied: unknown[] = [];
      const combatApi = {
        applyDamage: async (_c: string, enc: string, id: string, amount?: number) => (
          calls.push(`combat-apply ${enc} ${id} ${amount}`),
          {
            encounter: { id: 'enc', combatants: [{ id: 'k', hitPointsTemporary: left }] },
            pending: { temporaryTaken: 7 },
          }
        ),
        discardDamage: async (_c: string, enc: string, id: string) => (
          calls.push(`combat-discard ${enc} ${id}`),
          { encounter: { id: 'enc' } }
        ),
      };
      TestBed.configureTestingModule({
        providers: [
          { provide: TrapsClient, useValue: {} },
          { provide: CombatClient, useValue: fakeCombatClient(combatApi) },
          { provide: CastingClient, useValue: {} },
        ],
      });
      const fixture = TestBed.createComponent(TrapDamages);
      fixture.componentRef.setInput('damages', [damage({ encounterId: 'enc', combatantId: 'k' })]);
      fixture.componentRef.setInput('campaignId', 'c');
      fixture.componentRef.setInput('combat', {
        encounter: () => null,
        apply: (e: unknown) => applied.push(e),
      });
      fixture.detectChanges();
      const el = fixture.nativeElement as HTMLElement;
      Array.from(el.querySelectorAll('button'))
        .find((b) => b.textContent?.includes('Aplicar 7 de dano'))!
        .click();
      await fixture.whenStable();
      expect(calls).toEqual(['combat-apply enc d1 undefined']);
      expect(applied).toHaveLength(1);
      fixture.detectChanges();
      expect(el.textContent).toContain(
        `Dano de 7 aplicado a Toren, tudo nos PV temporários${said}.`,
      );
    },
  );

  it.each([
    ['enc', 'Esse dano não existe mais.'],
    ['', 'Essa armadilha, ou um desses personagens, não existe mais. Feche e tente de novo.'],
  ])('says what is gone, in the combat "%s": %s', async (encounterId, said) => {
    const gone = () => Promise.reject(new ConnectError('not found', Code.NotFound));
    TestBed.configureTestingModule({
      providers: [
        { provide: TrapsClient, useValue: { applyDamage: gone, discardDamage: gone } },
        {
          provide: CombatClient,
          useValue: fakeCombatClient({ applyDamage: gone, discardDamage: gone }),
        },
        { provide: CastingClient, useValue: {} },
      ],
    });
    const fixture = TestBed.createComponent(TrapDamages);
    fixture.componentRef.setInput('damages', [damage({ encounterId })]);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    for (const steps of [['Aplicar 7 de dano'], ['Não aplicar', 'Descartar']]) {
      for (const name of steps) {
        const press = Array.from(el.querySelectorAll('button'));
        press.find((b) => b.textContent?.includes(name))!.click();
        await fixture.whenStable();
        fixture.detectChanges();
      }
      expect(el.querySelector('[role=alert]')?.textContent).toContain(said);
    }
  });

  it('in a combat sends no amount for the number the steps leave', async () => {
    const calls: unknown[] = [];
    TestBed.configureTestingModule({
      providers: [
        { provide: TrapsClient, useValue: {} },
        {
          provide: CombatClient,
          useValue: fakeCombatClient({
            applyDamage: async (_c: string, _e: string, _id: string, amount?: number) => (
              calls.push(amount),
              { encounter: { id: 'enc', combatants: [] } }
            ),
          }),
        },
        { provide: CastingClient, useValue: {} },
      ],
    });
    const fixture = TestBed.createComponent(TrapDamages);
    fixture.componentRef.setInput('damages', [
      damage({ encounterId: 'enc', amount: 9, amountAfterSteps: 4 }),
    ]);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.detectChanges();
    Array.from((fixture.nativeElement as HTMLElement).querySelectorAll('button'))
      .find((b) => b.textContent?.includes('Aplicar 4 de dano'))!
      .click();
    await fixture.whenStable();
    expect(calls).toEqual([undefined]);
  });

  it('asks in place before discarding, with the focus on "Voltar"', async () => {
    const { fixture, el, button, calls } = setup();
    button('Não aplicar').click();
    fixture.detectChanges();
    expect(el.querySelector('[role=alertdialog]')?.textContent).toContain('Descartar o dano de 7?');
    button('Descartar').click();
    await fixture.whenStable();
    expect(calls).toEqual(['discard d1']);
  });

  it('puts the concentration line under what was applied, until the panel does something else (#1627)', async () => {
    const { fixture, el, button } = setup(damage(), {
      concentrationDc: 10,
      concentrationCastId: 'cast-1',
    });
    button('Aplicar 7 de dano').click();
    await fixture.whenStable();
    fixture.detectChanges();
    const region = el.querySelector('.td__said')!;
    expect(region.getAttribute('role')).toBe('status');
    expect(region.textContent).toContain('Dano de 7 aplicado a Toren.');
    expect(region.textContent).toContain('Toren se concentra em Bênção.');
    expect(region.textContent).toContain('A mesa rola o teste.');
    fixture.componentRef.setInput('panelActions', 1);
    await fixture.whenStable();
    fixture.detectChanges();
    expect(region.textContent).not.toContain('se concentra');
  });

  it('asks the save of the combatant when the running combat holds the concentration (#1830)', async () => {
    const asks: unknown[][] = [];
    TestBed.configureTestingModule({
      providers: [
        {
          provide: TrapsClient,
          useValue: { applyDamage: async () => ({ concentrationDc: 10, concentrationCastId: '' }) },
        },
        {
          provide: CombatClient,
          useValue: fakeCombatClient({
            askConcentrationSave: async (...args: unknown[]) => (
              asks.push(args.slice(0, 4)),
              { encounter: undefined }
            ),
          }),
        },
        { provide: CastingClient, useValue: {} },
      ],
    });
    const state = new CombatState();
    state.apply(
      encounter({
        id: 'enc',
        revision: 1,
        combatants: [
          combatant({
            id: 'cb',
            label: 'Toren',
            characterId: 'ct',
            kind: CombatantKind.PLAYER,
            concentrationSpell: 'spell:moonbeam',
            concentrationSpellNamePt: 'Raio Lunar',
          }),
        ],
      }),
    );
    const fixture = TestBed.createComponent(TrapDamages);
    fixture.componentRef.setInput('damages', [damage()]);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('combat', state);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const press = async (label: string) => {
      Array.from(el.querySelectorAll('button'))
        .find((b) => b.textContent?.includes(label))!
        .click();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    await press('Aplicar 7 de dano');
    expect(el.querySelector('.td__said')!.textContent).toContain(
      'Toren se concentra em Raio Lunar.',
    );
    expect(el.textContent).toContain('CD 10');
    await press('Pedir o teste');
    expect(asks).toEqual([['c', 'enc', 'cb', 7]]);
  });

  it('says a refusal of the line in an alert outside the status region (#1627)', async () => {
    const { fixture, el, button } = setup(damage(), {
      concentrationDc: 10,
      concentrationCastId: 'cast-1',
    });
    button('Aplicar 7 de dano').click();
    await fixture.whenStable();
    fixture.detectChanges();
    const alert = el.querySelector('[role=alert]')!;
    expect(alert.textContent?.trim()).toBe('');
    // The casting client of this setup only lists: ending fails.
    button('Perdeu a concentração').click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('[role=alert]')).toBe(alert);
    expect(alert.textContent?.trim()).not.toBe('');
    expect(el.querySelector('[role=status] [role=alert]')).toBeNull();
  });

  it('shows no line with no DC, as when the damage took the last hit points', async () => {
    const { fixture, el, button } = setup(damage(), {
      concentrationDc: 0,
      concentrationCastId: 'cast-1',
    });
    button('Aplicar 7 de dano').click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('app-concentration-line')).toBeNull();
  });

  describe('a resistance counts against the trap (#1166)', () => {
    const resisted = (extra = {}) =>
      damage({
        amount: 9,
        roll: { diceCount: 2, diceSides: 6, faces: [4, 5], total: 9 },
        damageTypePt: 'fogo',
        amountAfterSteps: 4,
        steps: [
          {
            kind: DamageStepKind.RESISTANCE,
            labelPt: 'Resistência a fogo (tiefling)',
            before: 9,
            after: 4,
          },
        ],
        ...extra,
      });
    const type = (s: ReturnType<typeof setup>, text: string) => {
      const input = s.el.querySelector<HTMLInputElement>('.td__input')!;
      input.value = text;
      input.dispatchEvent(new Event('input'));
      s.fixture.detectChanges();
    };

    it("draws the combat card's line, and starts from what the steps leave", () => {
      const { el, button } = setup(resisted());
      const flat = el.querySelector('app-damage-breakdown')!.textContent!.replace(/\s+/g, ' ');
      expect(flat).toContain('Resistência a fogo (tiefling): 9 → 4');
      expect(flat).toContain('Dano depois dos ajustes: 4');
      // The master ignores nothing here: a typed number is how they change it.
      expect(el.querySelector('input[type=checkbox]')).toBeNull();
      expect(el.querySelector<HTMLInputElement>('.td__input')!.value).toBe('4');
      expect(el.querySelector('.td__hp')?.textContent).toContain('36');
      expect(button('Aplicar 4 de dano')).toBeTruthy();
    });

    it('outside a combat sends the number it shows, so that one lands', async () => {
      const { fixture, el, button, calls } = setup(resisted());
      button('Aplicar 4 de dano').click();
      await fixture.whenStable();
      fixture.detectChanges();
      expect(calls).toEqual(['apply d1 4']);
      expect(el.textContent).toContain('Dano de 4 aplicado a Toren.');
    });

    it('says what the server says landed', async () => {
      const { fixture, el, button } = setup(resisted(), { damage: { appliedAmount: 4 } });
      button('Aplicar 4 de dano').click();
      await fixture.whenStable();
      fixture.detectChanges();
      expect(el.textContent).toContain('Dano de 4 aplicado a Toren.');
    });

    it('says the number sent when the server names none, as for the rolled one', async () => {
      const s = setup(resisted(), { damage: {} });
      type(s, '9');
      s.button('Aplicar 9 de dano').click();
      await s.fixture.whenStable();
      s.fixture.detectChanges();
      expect(s.el.textContent).toContain('Dano de 9 aplicado a Toren.');
    });

    it('keeps the number the master typed when the waiting damage is read again', async () => {
      const s = setup(resisted());
      type(s, '6');
      s.fixture.componentRef.setInput('damages', [resisted({ amountAfterSteps: 2 })]);
      await s.fixture.whenStable();
      s.fixture.detectChanges();
      expect(s.el.querySelector<HTMLInputElement>('.td__input')!.value).toBe('6');
    });

    it('says to a screen reader the half of a passed save, with no step', () => {
      const { el } = setup(damage({ amount: 3, half: true }));
      expect(el.querySelector('[aria-live=polite]')!.textContent!.trim()).toBe(
        'Fosso escondido pegou Toren: 2d6 (3, 4) = 7 de concussão. Dano depois dos ajustes: 3, esperando você aplicar.',
      );
    });

    it('says to a screen reader what the card applies, and again when a read moves it', async () => {
      const { fixture, el } = setup(resisted());
      const live = () => el.querySelector('[aria-live=polite]')!.textContent!.trim();
      expect(live()).toBe(
        'Fosso escondido pegou Toren: 2d6 (4, 5) = 9 de fogo. Dano depois dos ajustes: 4, esperando você aplicar.',
      );
      fixture.componentRef.setInput('damages', [
        resisted({ amountAfterSteps: undefined, steps: [] }),
      ]);
      await fixture.whenStable();
      expect(live()).toBe(
        'Fosso escondido pegou Toren: 2d6 (4, 5) = 9 de fogo, esperando você aplicar.',
      );
    });

    it('sends the rolled number the master typed back', async () => {
      const s = setup(resisted());
      type(s, '9');
      s.button('Aplicar 9 de dano').click();
      await s.fixture.whenStable();
      expect(s.calls).toEqual(['apply d1 9']);
    });

    it('asks and says the discard with what would land', async () => {
      const { fixture, el, button } = setup(resisted());
      button('Não aplicar').click();
      fixture.detectChanges();
      expect(el.querySelector('[role=alertdialog]')?.textContent).toContain(
        'Descartar o dano de 4?',
      );
      button('Descartar').click();
      await fixture.whenStable();
      fixture.detectChanges();
      expect(el.textContent).toContain('Dano de 4 descartado.');
    });

    const marked = (amount: number, amountAfterSteps: number) =>
      setup(
        resisted({
          amount,
          amountAfterSteps,
          instantDeath: { fromAmount: 80, hitPointsMax: 40 },
        }),
      );
    const mark = (s: ReturnType<typeof setup>) =>
      s.el.querySelector('app-instant-death-mark')!.textContent!.replace(/\s+/g, ' ').trim();

    it('marks instant death by what would land, not by what was rolled', () => {
      const s = marked(85, 42);
      expect(mark(s)).toBe('');
      type(s, '85');
      expect(mark(s)).toContain('Morte instantânea');
    });

    it('says when the typed number loses the instant death of what would land', () => {
      const s = marked(170, 85);
      expect(mark(s)).toContain('Morte instantânea');
      type(s, '40');
      expect(mark(s)).toBe('Com 40 de dano não há morte instantânea.');
    });
  });

  it('previews a druid in a beast form as the combat card does: temporary, the beast, then her own', () => {
    const { fixture, el } = setup(damage({ amount: 9 }));
    fixture.componentRef.setInput('vitals', [
      {
        ...VITALS[0],
        hitPointsTemporary: 4,
        wildShape: {
          beastKey: 'monster:wolf',
          beastNamePt: 'Lobo',
          hitPointsCurrent: 3,
          hitPointsMax: 11,
        },
      },
    ]);
    fixture.detectChanges();
    expect(el.querySelector('.td__hp')?.textContent?.replace(/\s+/g, ' ')).toContain(
      'Lobo: 3 de 11 PV, depois 0; o resto (2) passa para Toren: 40 de 40 PV, depois 38',
    );
  });

  describe('"Morte instantânea" (RN-03)', () => {
    // 40 hit points at most and at present: 80 kills outright.
    const lethal = () => damage({ amount: 85, instantDeath: { fromAmount: 80, hitPointsMax: 40 } });
    const region = (el: HTMLElement) => el.querySelector('app-instant-death-mark')!;
    const flat = (n: Element) => (n.textContent ?? '').replace(/\s+/g, ' ').trim();

    it('carries the mark between the hit points line and the buttons', () => {
      const { el } = setup(lethal());
      expect(region(el).getAttribute('role')).toBe('status');
      expect(flat(region(el))).toContain('Morte instantânea: sobram 45 de dano, o máximo é 40 PV.');
      expect(flat(region(el))).toContain(
        'Ao aplicar, Toren fica a 0 PV com três falhas, e você decide a morte.',
      );
      const children = [...el.querySelector('.td')!.children];
      const at = children.indexOf(region(el));
      expect(at).toBeGreaterThan(children.indexOf(el.querySelector('.td__hp')!));
      expect(at).toBeLessThan(children.indexOf(el.querySelector('.td__pair')!));
    });

    it('follows the typed number, and says nothing for an invalid one', () => {
      const { fixture, el } = setup(lethal());
      const before = region(el);
      const type = (text: string) => {
        const input = el.querySelector<HTMLInputElement>('.td__input')!;
        input.value = text;
        input.dispatchEvent(new Event('input'));
        fixture.detectChanges();
      };
      type('10');
      expect(region(el)).toBe(before);
      expect(flat(region(el))).toBe('Com 10 de dano não há morte instantânea.');
      type('80');
      expect(flat(region(el))).toContain('sobram 40 de dano');
      type('x');
      expect(flat(region(el))).toBe('');
    });

    it('is an empty region on a damage with no mark', () => {
      const { el } = setup();
      expect(flat(region(el))).toBe('');
      expect(region(el).classList).toContain('mr-visually-hidden');
    });
  });
});

describe('TrapDamages: a damage that waits for a window of the combat', () => {
  const concentrator = combatant({
    id: 't',
    label: 'Toren',
    kind: CombatantKind.PLAYER,
    characterId: 'ct',
  });
  const fight = (revision: number, waiting: boolean) =>
    encounter({
      id: 'enc',
      revision,
      combatants: [concentrator],
      reactionWindows: waiting
        ? [
            reactionWindow({
              id: 'w1',
              kind: ReactionKind.CONCENTRATION_SAVE,
              reactorId: 't',
              reactorLabel: 'Toren',
              reactorIsPlayer: true,
            }),
          ]
        : [],
    });
  const hit = (id: string, damageTypePt: string, encounterId = 'enc') =>
    damage({ id, damageTypePt, encounterId, combatantId: 't' });
  const WHY = 'Espere o teste de concentração de Toren.';

  function setup(damages: ReturnType<typeof damage>[], start = fight(1, false)) {
    const applyDamage = vi.fn().mockResolvedValue({ encounter: fight(2, true) });
    TestBed.configureTestingModule({
      providers: [
        { provide: TrapsClient, useValue: {} },
        { provide: CombatClient, useValue: fakeCombatClient({ applyDamage }) },
        { provide: CastingClient, useValue: {} },
      ],
    });
    const combat = new CombatState();
    combat.apply(start);
    const fixture = TestBed.createComponent(TrapDamages);
    fixture.componentRef.setInput('damages', damages);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('combat', combat);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const apply = () =>
      Array.from(el.querySelectorAll('button')).find((b) => b.textContent?.includes('Aplicar'))!;
    const enter = () =>
      el
        .querySelector<HTMLInputElement>('.td__input')!
        .dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    return { fixture, el, combat, applyDamage, apply, enter };
  }

  it('holds the second damage while the save of the first waits, and frees it when it closes', async () => {
    const second = hit('d2', 'veneno');
    const { fixture, el, combat, applyDamage, apply, enter } = setup([
      hit('d1', 'perfurante'),
      second,
    ]);
    expect(el.textContent).not.toContain('Espere');
    apply().click();
    await fixture.whenStable();
    fixture.componentRef.setInput('damages', [second]);
    fixture.detectChanges();

    const line = el.querySelector('#held-d2')!;
    expect(line.textContent?.trim()).toBe(`block${WHY}`);
    expect(apply().getAttribute('aria-disabled')).toBe('true');
    expect(apply().getAttribute('aria-describedby')).toBe('held-d2');
    apply().click();
    enter();
    await fixture.whenStable();
    expect(applyDamage).toHaveBeenCalledTimes(1);

    combat.apply(fight(3, false));
    fixture.detectChanges();
    expect(el.querySelector('#held-d2')).toBeNull();
    expect(apply().getAttribute('aria-disabled')).not.toBe('true');
    expect(apply().getAttribute('aria-describedby')).toBeNull();
    enter();
    await fixture.whenStable();
    expect(applyDamage).toHaveBeenCalledTimes(2);
  });

  it('is held by a window another combatant answers, as a damage with no cast is', () => {
    const start = encounter({
      id: 'enc',
      revision: 1,
      combatants: [concentrator],
      reactionWindows: [
        reactionWindow({
          id: 'w1',
          kind: ReactionKind.CONCENTRATION_SAVE,
          reactorId: 'o',
          reactorLabel: 'Brisa',
          reactorIsPlayer: true,
        }),
      ],
    });
    const { el, apply } = setup([hit('d1', 'veneno')], start);
    expect(el.querySelector('#held-d1')?.textContent).toContain(
      'Espere o teste de concentração de Brisa.',
    );
    expect(apply().getAttribute('aria-disabled')).toBe('true');
  });

  it('stays off when the window closes while the amount is empty', () => {
    const { fixture, el, combat, apply } = setup([hit('d1', 'veneno')], fight(1, true));
    const input = el.querySelector<HTMLInputElement>('.td__input')!;
    input.value = '';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    combat.apply(fight(2, false));
    fixture.detectChanges();
    expect(el.querySelector('#held-d1')).toBeNull();
    expect(apply().getAttribute('aria-disabled')).toBe('true');
  });

  it('has no such line outside a fight', () => {
    const { el, apply } = setup([hit('d1', 'veneno', '')], fight(1, true));
    expect(el.textContent).not.toContain('Espere');
    expect(apply().getAttribute('aria-disabled')).not.toBe('true');
  });
});
