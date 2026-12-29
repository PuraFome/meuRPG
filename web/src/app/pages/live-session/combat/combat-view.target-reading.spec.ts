import { Code, ConnectError } from '@connectrpc/connect';
import {
  ApplicationRef,
  type Type,
  EnvironmentInjector,
  Injector,
  createComponent,
} from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { create } from '@bufbuild/protobuf';
import { onTestFinished } from 'vitest';

import {
  AttackTargetsSchema,
  ResourceTargetSchema,
  CombatantKind,
  CombatantSide,
  DartsAtSlotSchema,
  EncounterMode,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import {
  ContestAttackOptionKind,
  CheckOptionSchema,
  ContestActionSchema,
  ContestAttackOptionSchema,
  ContestSkill,
  ContestSkillOptionSchema,
  ContestTargetReason,
  ContestTargetSchema,
  ContestTurnStateSchema,
} from '../../../../gen/meurpg/play/v1/contest_types_pb';
import {
  ActionEconomy,
  DisabledReasonCode,
  FeatureTargetWho,
  UseScope,
  ActionOptionSchema,
  ActionSchema,
  AttackKind,
  AttackOptionSchema,
  AttackSchema,
  SlotChoiceSchema,
  SpellOptionSchema,
  TurnOptionsSchema,
} from '../../../../gen/meurpg/rules/v1/rules_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { ContestClient } from '../../../core/combat/contest-client';
import { ResourceClient } from '../../../core/resources/resources-client';
import { PHONE_QUERY } from '../../../shared/map-view/media-query';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';
import { ContestSheet } from './contest-sheet/contest-sheet';
import { HelpSheet } from './help-sheet/help-sheet';
import { HideSheet } from './hide-sheet/hide-sheet';
import { BardicInspirationSheet } from './bardic-inspiration-sheet/bardic-inspiration-sheet';
import { LayOnHandsSheet } from './lay-on-hands-sheet/lay-on-hands-sheet';
import { ReadySheet } from './ready-sheet/ready-sheet';
import { UseFeatureSheet } from './use-feature-sheet/use-feature-sheet';

// A choice on the map follows the turn's options until it is confirmed: a walk makes them old, and old ones offer nothing.

const READING = 'Lendo as suas opções…';
const LOST = 'O alvo escolhido não pode mais ser escolhido. Escolha outro.';
const NOBODY = 'Não há ninguém ao alcance.';

const GONE_READY = 'O que você escolheu não pode mais ser preparado. Escolha de novo.';
const lost = () => new ConnectError('down', Code.Unavailable);

const toren = (col: number) =>
  combatant({
    id: 'p',
    label: 'Toren',
    kind: CombatantKind.PLAYER,
    side: CombatantSide.PARTY,
    characterId: 'p-c',
    mine: true,
    col,
    row: 5,
  });
const at = (revision: number, col: number) =>
  encounter({
    revision,
    mode: EncounterMode.GRID,
    currentCombatantId: 'p',
    gridColumns: 24,
    gridRows: 16,
    combatants: [
      toren(col),
      combatant({ id: 'o', label: 'Orla', kind: CombatantKind.PLAYER, side: CombatantSide.PARTY }),
      combatant({ id: 'g1', label: 'Goblin 1', col: 8, row: 5 }),
      combatant({ id: 'g2', label: 'Goblin 2', col: 12, row: 3 }),
    ],
  });

/** The options of a square: who of the two goblins stands within reach. `held`: a goblin grapples Toren. */
function options(near: readonly string[], held = false) {
  const who = ['g1', 'g2'].map((id) =>
    create(TargetInReachSchema, {
      combatantId: id,
      label: `Goblin ${id[1]}`,
      tooFar: !near.includes(id),
      distanceFt: near.includes(id) ? 5 : 30,
    }),
  );
  const touchable = near.map((id) =>
    create(ResourceTargetSchema, {
      target: create(TargetInReachSchema, { combatantId: id, label: `Goblin ${id[1]}` }),
    }),
  );
  const listed = (keys: readonly string[]) =>
    keys.map((actionKey) => ({ actionKey, targets: touchable }));
  return {
    options: create(TurnOptionsSchema, {
      featureActions: [
        ['feature:lay-on-hands', 'Cura pelas Mãos'],
        ['feature:bardic-inspiration-d6', 'Inspiração de Bardo'],
        ['feature:halo', 'Halo'],
      ].map(([key, namePt]) =>
        create(ActionOptionSchema, {
          enabled: true,
          action: create(ActionSchema, { key, namePt }),
          viaUseFeature: key === 'feature:halo',
          targetMin: 1,
          targetMax: 1,
          targetWho: FeatureTargetWho.ENEMY,
          useScope: UseScope.TURN,
          useTotal: 1,
          useLeft: 1,
        }),
      ),
      standardActions: [
        ['standard:help', 'Ajudar'],
        ['standard:hide', 'Esconder'],
        ['standard:search', 'Procurar'],
        ...(near.includes('g2') ? [['standard:dodge', 'Esquivar']] : []),
      ].map(([key, namePt]) =>
        create(ActionOptionSchema, {
          enabled: true,
          action: create(ActionSchema, { key, namePt }),
        }),
      ),
      attacks: [
        create(AttackOptionSchema, {
          enabled: true,
          attack: create(AttackSchema, {
            key: 'equipment:dagger',
            name: 'Dagger',
            namePt: 'Adaga',
            kind: AttackKind.WEAPON,
            rangeFt: 20,
          }),
        }),
      ],
      spells: [
        create(SpellOptionSchema, {
          spell: { key: 'spell:burning-hands', name: 'Burning Hands', namePt: 'Mãos', level: 1 },
          economy: ActionEconomy.ACTION,
          enabled: true,
          slots: (near.includes('g2') ? [1, 2] : [2]).map((level) =>
            create(SlotChoiceSchema, { level, free: 1 }),
          ),
        }),
        create(SpellOptionSchema, {
          spell: {
            key: 'spell:magic-missile',
            name: 'Magic Missile',
            namePt: 'Mísseis Mágicos',
            level: 1,
          },
          economy: ActionEconomy.ACTION,
          enabled: true,
          slots: [create(SlotChoiceSchema, { level: 1, free: 2 })],
        }),
      ],
    }),
    attackTargets: [create(AttackTargetsSchema, { attackKey: 'equipment:dagger', targets: who })],
    spellTargets: [
      create(SpellTargetsSchema, {
        spellKey: 'spell:magic-missile',
        targets: who.filter((t) => !t.tooFar),
        darts: [create(DartsAtSlotSchema, { slotLevel: 1, darts: 3 })],
      }),
    ],
    contestAttackOptions: [
      create(ContestAttackOptionSchema, {
        kind: ContestAttackOptionKind.GRAPPLE,
        replacesAttack: true,
        enabled: true,
        targets: ['g1', 'g2'].map((id) =>
          create(ContestTargetSchema, {
            combatantId: id,
            eligible: near.includes(id),
            reason: near.includes(id)
              ? ContestTargetReason.UNSPECIFIED
              : ContestTargetReason.OUT_OF_REACH,
          }),
        ),
      }),
    ],
    contestState: create(ContestTurnStateSchema, {
      hideActions: [
        create(ContestActionSchema, {
          key: 'standard:hide',
          economy: ActionEconomy.ACTION,
          enabled: true,
        }),
      ],
      hideOption: create(CheckOptionSchema, { modifier: near.length, known: true }),
      ...(held
        ? {
            grappled: true,
            canEscape: true,
            grapplerId: near[0],
            escapeOptions: [
              create(ContestSkillOptionSchema, {
                skill: ContestSkill.ATHLETICS,
                modifier: near.length,
              }),
            ],
          }
        : {}),
    }),
    pendingDamages: [],
    resourceTargets: listed(['feature:lay-on-hands', 'feature:bardic-inspiration-d6']),
    featureTargets: listed(['feature:halo']),
    maneuverDice: [],
  };
}

async function mount(held_ = false) {
  const held: ((o: unknown) => void)[] = [];
  let reads = 0;
  const useFeature = vi.fn(async () => ({ encounter: at(1, 2) }) as never);
  const readyAction = vi.fn(async () => at(1, 2) as never);
  const m = mountCombatView({
    enc: at(1, 2),
    matches: [PHONE_QUERY],
    inputs: {
      vitals: [{ characterId: 'p-c', resources: [{ key: 'lay_on_hands', total: 10, used: 0 }] }],
    },
    api: {
      useFeature,
      readyAction,
      turnOptions: () =>
        reads++ === 0 ? options(['g1', 'g2'], held_) : new Promise((resolve) => held.push(resolve)),
    },
  });
  m.mapState.setMap({
    id: 'map',
    name: 'Cripta do Corvo',
    image: { url: '/m.png', width: 100, height: 100 },
  } as never);
  const draw = async () => {
    m.fixture.detectChanges();
    await settle(m.fixture, 2);
  };
  await draw();
  const click = async (selector: string) => {
    m.el.querySelector<HTMLButtonElement>(selector)!.click();
    await draw();
  };
  const bar = () => m.el.querySelector('app-target-bar')!;
  const press = async (text: string) => {
    [...m.el.querySelectorAll('button')]
      .find((b) => (b.getAttribute('aria-label') ?? b.textContent!.trim()).endsWith(text))!
      .click();
    await draw();
  };
  return {
    ...m,
    useFeature,
    readyAction,
    press,
    ready: async () => {
      await m.view.sheets.actions.openReady();
      await draw();
    },
    bar,
    draw,
    standard: async (name: string) => {
      [...m.el.querySelectorAll<HTMLButtonElement>('.std__btn')]
        .find((b) => b.textContent?.trim() === name)!
        .click();
      await draw();
    },
    row: async (name: string) => {
      [...m.el.querySelectorAll('app-action-row')]
        .find((r) => r.querySelector('.row__name')?.textContent?.trim() === name)!
        .querySelector('button')!
        .click();
      await draw();
    },
    attack: () => press('Atacar com Adaga'),
    feature: async (key: string) => {
      await m.view.useFeature(key);
      await draw();
    },
    tap: (id: string) => click(`.cm__pick[data-pick="${id}"]`),
    confirm: () =>
      [...bar().querySelectorAll('button')].find((b) => b.textContent!.includes('Confirmar'))!,
    marks: () =>
      [...m.el.querySelectorAll('.cm__pick')].map((b) => b.getAttribute('aria-label') ?? ''),
    /** Toren walks: the options are read again, and the answer is held. */
    walk: async () => {
      m.state.apply(at(2, 4));
      await draw();
    },
    answer: async (
      near: readonly string[],
      change?: (turn: ReturnType<typeof options>['options']) => void,
    ) => {
      const next = options(near, held_);
      change?.(next.options);
      held.shift()!(next);
      await draw();
    },
  };
}

describe('CombatView: a choice on the map while the options are read', () => {
  it.each(['attack', 'grapple'] as const)(
    'offers nothing from the old square of the %s, and drops a pick the new one does not offer',
    async (action) => {
      const m = await mount();
      if (action === 'attack') {
        await m.attack();
      } else {
        await m.row('Agarrar');
      }
      await m.tap('g2');
      expect(m.confirm().getAttribute('aria-disabled')).toBeNull();
      await m.walk();
      expect(m.bar().textContent).toContain(READING);
      expect(m.confirm().getAttribute('aria-disabled')).toBe('true');
      expect(m.marks().filter((name) => name.startsWith('Escolher'))).toEqual([]);
      await m.tap('g1');
      expect(m.confirm().getAttribute('aria-disabled')).toBe('true');

      await m.answer(['g1']);
      expect(m.bar().textContent).not.toContain(READING);
      expect(m.bar().textContent).toContain(LOST);
      expect(m.bar().querySelector('[role="status"].mr-visually-hidden')?.textContent).toContain(
        LOST,
      );
      expect(m.confirm().getAttribute('aria-disabled')).toBe('true');
      // The player's "Agarrar" offers only who stands within reach.
      const goblin2 = action === 'attack' ? ['Goblin 2: fora de alcance'] : [];
      expect(m.marks()).toEqual(['Escolher Goblin 1 como alvo', ...goblin2]);
      await m.tap('g1');
      expect(m.bar().textContent).not.toContain(LOST);
      expect(m.confirm().getAttribute('aria-disabled')).toBeNull();
    },
  );

  it('draws no chip on the map while they are read', async () => {
    const m = await mount();
    await m.attack();
    await m.walk();
    await m.answer(['g1']);
    await m.tap('g2');
    expect(m.el.querySelector('.cm__why')?.textContent).toContain('fora de alcance');
    await m.walk();
    expect(m.bar().textContent).toContain(READING);
    expect(m.el.querySelector('.cm__why')).toBeNull();
  });

  it('takes back the darts of a creature that is offered no more, and keeps the others', async () => {
    const m = await mount();
    await m.press('Conjurar Mísseis Mágicos');
    await m.tap('g1');
    await m.tap('g2');
    await m.walk();
    expect(m.bar().textContent).toContain(READING);
    await m.answer(['g1']);
    expect(m.bar().textContent).toContain('1 de 3 dardos');
    expect(m.bar().textContent).toContain(LOST);
  });

  it('offers on the map who the walk brought within reach, to one who presses at once', async () => {
    const m = await mount();
    await m.walk();
    await m.attack();
    expect(m.marks().filter((name) => name.startsWith('Escolher'))).toEqual([]);
    await m.answer(['g1']);
    expect(m.marks()).toEqual(['Escolher Goblin 1 como alvo', 'Goblin 2: fora de alcance']);
  });

  it('says there is nobody to tap, and stays until it is left', async () => {
    const m = await mount();
    await m.attack();
    await m.tap('g1');
    await m.walk();
    await m.answer([]);
    expect(m.bar().textContent).toContain(NOBODY);
    expect(m.marks()).toEqual([]);
    expect(m.confirm().getAttribute('aria-disabled')).toBe('true');
    await m.press('Cancelar');
    expect(m.el.querySelector('app-target-bar')).toBeNull();
  });

  it('does not take the focus back when an answer comes', async () => {
    // jsdom's window is 1024 px wide, where target-bar.ts hides the phone bar: its host stays displayed here.
    const style = document.createElement('style');
    style.textContent = '.bar { display: block !important; }';
    document.head.appendChild(style);
    onTestFinished(() => style.remove());
    const m = await mount();
    await m.attack();
    const cancel = [...m.bar().querySelectorAll('button')].find((b) =>
      b.textContent!.includes('Cancelar'),
    )!;
    cancel.focus();
    expect(document.activeElement).toBe(cancel);
    await m.walk();
    await m.answer(['g1']);
    expect(document.activeElement).toBe(cancel);
  });
});

/** The sheet the page opened, drawn with the data the page gave it. */
function show(component: Type<unknown>, data: unknown) {
  const ref = { close: () => undefined, disableClose: false };
  const sheet = createComponent(component, {
    environmentInjector: TestBed.inject(EnvironmentInjector),
    elementInjector: Injector.create({
      parent: TestBed.inject(Injector),
      providers: [
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: ref },
      ],
    }),
  });
  TestBed.inject(ApplicationRef).attachView(sheet.hostView);
  const el = sheet.location.nativeElement as HTMLElement;
  // In the document, so a click on a radio or a box says it changed.
  document.body.appendChild(el);
  onTestFinished(() => el.remove());
  const draw = async () => {
    TestBed.tick();
    await settle({ detectChanges: () => TestBed.tick(), whenStable: async () => undefined }, 2);
  };
  const text = () => el.textContent!.replace(/\s+/g, ' ');
  const button = (name: string) =>
    [...el.querySelectorAll('button')].find((b) => b.textContent!.trim().endsWith(name))!;
  const radio = (label: string) =>
    [...el.querySelectorAll('label')]
      .find((l) => l.textContent!.includes(label))
      ?.querySelector('input');
  const choose = async (label: string) => {
    radio(label)!.click();
    await draw();
  };
  return { el, draw, text, button, radio, choose };
}

describe('CombatView: an open sheet while the options are read', () => {
  it('"Agarrar" rolls nothing until they come, and drops a target they no longer offer', async () => {
    const m = await mount();
    await m.walk();
    await m.row('Agarrar');
    await m.press('Escolher na lista');
    const s = show(ContestSheet, m.opened[0].config.data);
    await s.draw();
    await s.choose('Tenho uma mão livre');
    await s.choose('Goblin 2');
    expect(s.text()).toContain(READING);
    expect(s.button('Rolar a disputa').getAttribute('aria-disabled')).toBe('true');

    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).not.toContain(READING);
    expect(s.text()).toContain(LOST);
    expect(s.text()).not.toContain('Goblin 2');
    expect(s.radio('Goblin 1')!.checked).toBe(false);
    expect(s.button('Rolar a disputa').getAttribute('aria-disabled')).toBe('true');
  });

  it('"Escapar" rolls nothing until they come, and then by what they say', async () => {
    const m = await mount(true);
    await m.walk();
    await m.row('Escapar');
    const s = show(ContestSheet, m.opened[0].config.data);
    await s.draw();
    expect(s.text()).toContain(READING);
    expect(s.button('Rolar no app').getAttribute('aria-disabled')).toBe('true');

    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).not.toContain(READING);
    expect(s.text()).toContain('Seu modificador: +1');
    expect(s.button('Rolar no app').getAttribute('aria-disabled')).not.toBe('true');
  });

  it('"Ajudar" sends nothing until they come, and drops a target that is out of reach now', async () => {
    const m = await mount();
    await m.walk();
    await m.standard('Ajudar');
    const s = show(HelpSheet, m.opened[0].config.data);
    await s.draw();
    await s.choose('Um ataque');
    await s.draw();
    s.button('Continuar').click();
    await s.draw();
    await s.choose('Orla ataca o Goblin 2');
    expect(s.text()).toContain(READING);
    expect(s.button('Ajudar Orla').getAttribute('aria-disabled')).toBe('true');

    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).not.toContain(READING);
    expect(s.text()).toContain(LOST);
    expect(s.el.querySelector('input[name="help-target"]:checked')).toBeNull();
    expect(s.button('Ajudar Orla').getAttribute('aria-disabled')).toBe('true');
  });

  it('"Esconder" rolls nothing until they come, and then by what they say', async () => {
    const m = await mount();
    await m.walk();
    await m.standard('Esconder');
    const s = show(HideSheet, m.opened[0].config.data);
    await s.draw();
    expect(s.text()).toContain(READING);
    expect(s.button('Rolar no app').getAttribute('aria-disabled')).toBe('true');

    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).not.toContain(READING);
    expect(s.text()).toContain('Seu teste de Furtividade: +1.');
    expect(s.button('Rolar no app').getAttribute('aria-disabled')).not.toBe('true');
  });

  it('"Ajudar" whose answer was lost follows nothing and sends the same request again', async () => {
    const m = await mount();
    const help = vi.spyOn(TestBed.inject(ContestClient), 'help').mockRejectedValue(lost());
    await m.standard('Ajudar');
    const s = show(HelpSheet, m.opened[0].config.data);
    await s.draw();
    await s.choose('Um ataque');
    s.button('Continuar').click();
    await s.draw();
    await s.choose('Orla ataca o Goblin 2');
    s.button('Ajudar Orla').click();
    await s.draw();

    await m.walk();
    await s.draw();
    expect(s.text()).not.toContain(READING);
    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).not.toContain(LOST);
    expect(s.radio('Goblin 2')!.checked).toBe(true);
    s.button('Ajudar Orla').click();
    await s.draw();
    expect(help.mock.calls).toHaveLength(2);
    expect(help.mock.calls[1]).toEqual(help.mock.calls[0]);
  });

  it('"Esconder" whose answer was lost follows nothing and sends the same request again', async () => {
    const m = await mount();
    const hide = vi.spyOn(TestBed.inject(ContestClient), 'hide').mockRejectedValue(lost());
    await m.standard('Esconder');
    const s = show(HideSheet, m.opened[0].config.data);
    await s.draw();
    s.button('Rolar no app').click();
    await s.draw();

    await m.walk();
    await s.draw();
    expect(s.text()).not.toContain(READING);
    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).toContain('Seu teste de Furtividade: +2.');
    s.button('Rolar no app').click();
    await s.draw();
    expect(hide.mock.calls).toHaveLength(2);
    expect(hide.mock.calls[1]).toEqual(hide.mock.calls[0]);
  });

  type Mounted = Awaited<ReturnType<typeof mount>>;
  const uses = [
    {
      name: 'Cura pelas Mãos',
      key: 'feature:lay-on-hands',
      sheet: LayOnHandsSheet,
      sends: () => vi.spyOn(TestBed.inject(ResourceClient), 'useLayOnHands'),
    },
    {
      name: 'Inspiração de Bardo',
      key: 'feature:bardic-inspiration-d6',
      sheet: BardicInspirationSheet,
      sends: () => vi.spyOn(TestBed.inject(ResourceClient), 'giveBardicInspiration'),
    },
    {
      name: 'Usar',
      key: 'feature:halo',
      sheet: UseFeatureSheet,
      sends: (m: Mounted) => m.useFeature,
    },
  ];
  const confirmOf = (el: HTMLElement) =>
    [...el.querySelectorAll<HTMLButtonElement>('.pair button')].find(
      (b) => !b.textContent!.includes('Cancelar'),
    )!;

  it.each(uses)(
    '"$name" sends nothing until they come, and drops a target they no longer offer',
    async ({ key, sheet, sends }) => {
      const m = await mount();
      const send = sends(m);
      await m.walk();
      await m.feature(key);
      const s = show(sheet, m.opened[0].config.data);
      await s.draw();
      await s.choose('Goblin 2');
      expect(s.text()).toContain(READING);
      expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
      confirmOf(s.el).click();
      expect(send).not.toHaveBeenCalled();

      await m.answer(['g1']);
      await s.draw();
      expect(s.text()).not.toContain(READING);
      expect(s.text()).toContain(LOST);
      expect(s.text()).not.toContain('Goblin 2');
      expect(s.radio('Goblin 1')!.checked).toBe(false);
      expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
    },
  );

  it.each(uses)(
    '"$name" whose answer was lost follows nothing and sends the same request again',
    async ({ key, sheet, sends }) => {
      const m = await mount();
      const send = sends(m).mockRejectedValue(lost());
      await m.feature(key);
      const s = show(sheet, m.opened[0].config.data);
      await s.draw();
      await s.choose('Goblin 2');
      confirmOf(s.el).click();
      await s.draw();

      await m.walk();
      await s.draw();
      expect(s.text()).not.toContain(READING);
      await m.answer(['g1']);
      await s.draw();
      expect(s.text()).not.toContain(LOST);
      expect(s.radio('Goblin 2')!.checked).toBe(true);
      confirmOf(s.el).click();
      await s.draw();
      expect(send.mock.calls).toHaveLength(2);
      expect(send.mock.calls[1]).toEqual(send.mock.calls[0]);
    },
  );

  it('"Ajudar" chooses nobody by itself once a pick went', async () => {
    const m = await mount();
    await m.walk();
    await m.standard('Ajudar');
    const s = show(HelpSheet, m.opened[0].config.data);
    await s.draw();
    await s.choose('Um ataque');
    s.button('Continuar').click();
    await s.draw();
    await s.choose('Orla ataca o Goblin 2');
    await m.answer(['g1']);
    await s.draw();
    s.button('Voltar').click();
    await s.draw();
    s.button('Continuar').click();
    await s.draw();
    expect(s.el.querySelector('input[name="help-target"]:checked')).toBeNull();
    expect(s.button('Ajudar Orla').getAttribute('aria-disabled')).toBe('true');
  });

  async function halo(m: Mounted) {
    await m.walk();
    await m.feature('feature:halo');
    const s = show(UseFeatureSheet, m.opened[0].config.data);
    await s.draw();
    await s.choose('Goblin 1');
    return s;
  }
  const haloOf = (turn: ReturnType<typeof options>['options']) =>
    turn.featureActions.find((a) => a.action?.key === 'feature:halo')!;

  it('"Usar" shows what the feature allows now, and is off with the reason', async () => {
    const m = await mount();
    const s = await halo(m);
    expect(s.text()).toContain('restam 1 de 1');
    await m.answer(['g1'], (turn) =>
      Object.assign(haloOf(turn), {
        enabled: false,
        useLeft: 0,
        reason: { code: DisabledReasonCode.ALREADY_USED_THIS_TURN },
      }),
    );
    await s.draw();
    expect(s.text()).toContain('restam 0 de 1');
    expect(s.text()).toContain('Já usado neste turno.');
    expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
    confirmOf(s.el).click();
    expect(m.useFeature).not.toHaveBeenCalled();
  });

  it('"Usar" is off and says so when the feature is offered no more', async () => {
    const m = await mount();
    const s = await halo(m);
    await m.answer(['g1'], (turn) => {
      turn.featureActions.splice(turn.featureActions.indexOf(haloOf(turn)), 1);
    });
    await s.draw();
    expect(s.text()).toContain('Esta característica não pode mais ser usada.');
    expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
    confirmOf(s.el).click();
    expect(m.useFeature).not.toHaveBeenCalled();
  });

  /** The sheet of "Preparar", with its trigger written and the card of `kind` picked. */
  async function readySheet(m: Mounted, kind: string) {
    await m.ready();
    const s = show(ReadySheet, m.opened[0].config.data);
    await s.draw();
    const trigger = s.el.querySelector('textarea')!;
    trigger.value = 'quando o goblin avançar';
    trigger.dispatchEvent(new Event('input'));
    s.button(kind).click();
    await s.draw();
    return s;
  }

  it('"Preparar" sends nothing until they come, and drops an action they no longer offer', async () => {
    const m = await mount();
    await m.walk();
    const s = await readySheet(m, 'Outra');
    await s.choose('Esquivar');
    expect(s.text()).toContain(READING);
    expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
    confirmOf(s.el).click();
    expect(m.readyAction).not.toHaveBeenCalled();

    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).not.toContain(READING);
    expect(s.text()).toContain(GONE_READY);
    expect(s.text()).not.toContain('Esquivar');
    expect(s.radio('Procurar')!.checked).toBe(false);
    expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
  });

  it('"Preparar" drops a slot that can be spent no more, and picks no other', async () => {
    const m = await mount();
    await m.walk();
    const s = await readySheet(m, 'Magia');
    await s.choose('Mãos');
    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).toContain(GONE_READY);
    expect(s.button('2º nível · resta 1').getAttribute('aria-pressed')).toBe('false');
    expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
  });

  it('"Preparar" takes the slot with a spell that is offered no more', async () => {
    const m = await mount();
    await m.walk();
    const s = await readySheet(m, 'Magia');
    await s.choose('Mãos');
    expect(s.text()).toContain('Ação e espaço de 1º nível:');
    await m.answer(['g1'], (turn) => {
      turn.spells.splice(0, 1);
    });
    await s.draw();
    expect(s.text()).toContain(GONE_READY);
    expect(s.text()).not.toContain('Ação e espaço de');
  });

  it('"Preparar" says why what was chosen cannot be prepared, and asks for no other', async () => {
    const m = await mount();
    await m.walk();
    const s = await readySheet(m, 'Magia');
    await s.choose('Mãos');
    await m.answer(['g1'], (turn) => {
      for (const spell of turn.spells) {
        Object.assign(spell, {
          enabled: false,
          reason: { code: DisabledReasonCode.ACTION_USED },
        });
      }
    });
    await s.draw();
    expect(s.text()).toContain('O que você escolheu não pode mais ser preparado: ação já usada.');
    expect(s.text()).not.toContain('Escolha de novo');
    expect(confirmOf(s.el).getAttribute('aria-disabled')).toBe('true');
  });

  it('"Preparar" whose answer was lost follows nothing and sends the same request again', async () => {
    const m = await mount();
    m.readyAction.mockRejectedValue(lost());
    const s = await readySheet(m, 'Outra');
    await s.choose('Esquivar');
    confirmOf(s.el).click();
    await s.draw();

    await m.walk();
    await s.draw();
    expect(s.text()).not.toContain(READING);
    await m.answer(['g1']);
    await s.draw();
    expect(s.text()).not.toContain(GONE_READY);
    expect(s.radio('Esquivar')!.checked).toBe(true);
    confirmOf(s.el).click();
    await s.draw();
    expect(m.readyAction.mock.calls).toHaveLength(2);
    expect(m.readyAction.mock.calls[1]).toEqual(m.readyAction.mock.calls[0]);
  });
});
