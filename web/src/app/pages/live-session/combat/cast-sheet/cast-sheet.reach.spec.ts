import { create } from '@bufbuild/protobuf';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantState,
  SpellCastSchema,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  ActionEconomy,
  MetamagicOptionSchema,
  SpellAttackType,
  SpellDetailsSchema,
  SpellRangeKind,
  SpellTargetKind,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { CastSheet, type CastSheetData } from './cast-sheet';

// #1475: in a combat without a map the cast sheet asks, for a player's ranged spell with no attack roll, whether each target is
// beyond reach, and sends the answer with the cast.

const flat = (n: Element | null | undefined) => n?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

const reach = (id: string, label: string, feet: number) =>
  create(TargetInReachSchema, {
    combatantId: id,
    label,
    state: CombatantState.UNHURT,
    distanceFt: feet,
  });

describe('CastSheet: the mark "beyond reach" (#1475)', () => {
  const castSpell = vi.fn();

  function open(
    over: {
      theatre?: boolean;
      attack?: SpellAttackType;
      range?: SpellRangeKind;
      target?: SpellTargetKind;
      distant?: boolean;
    } = {},
  ) {
    TestBed.resetTestingModule();
    const nael = combatant({ id: 'n', label: 'Nael', mine: true, characterId: 'nc' });
    const data = {
      campaignId: 'c',
      encounterId: 'enc',
      casterId: 'n',
      round: 2,
      spellKey: 'spell:ray-of-frost',
      name: 'Raio de Gelo',
      level: 0,
      concentration: false,
      cantripDice: '1d8',
      economy: ActionEconomy.ACTION,
      slots: [],
      usage: [],
      pact: null,
      targets: create(SpellTargetsSchema, {
        spellKey: 'spell:ray-of-frost',
        maxTargets: 1,
        targets: [reach('g1', 'Goblin 1', 20), reach('g2', 'Goblin 2', 25)],
      }),
      shieldFree: null,
      shieldName: '',
      attackBonus: 0,
      diceMode: DiceMode.PLAYERS_CHOOSE,
      preference: DicePreference.APP,
      state: { encounter: signal(encounter({ combatants: [nael] })), apply: vi.fn() },
      metamagic: over.distant
        ? [
            create(MetamagicOptionSchema, {
              key: 'feature:metamagic-distant-spell',
              namePt: 'Magia Distante',
              cost: 1,
              summaryPt: 'Magia Distante: efeito',
              allowed: true,
            }),
          ]
        : [],
      sorceryPoints: over.distant ? { left: 5, total: 5 } : null,
      ...(over.theatre === undefined ? {} : { theatre: over.theatre }),
    } as unknown as CastSheetData;
    TestBed.configureTestingModule({
      providers: [
        { provide: CombatClient, useValue: fakeCombatClient({ castSpell }) },
        {
          provide: SpellCatalog,
          useValue: {
            details: () =>
              Promise.resolve(
                create(SpellDetailsSchema, {
                  range: { kind: over.range ?? SpellRangeKind.RANGED, distanceFt: 60 },
                  ...(over.target === undefined ? {} : { target: { kind: over.target } }),
                  ...(over.attack ? { attackType: over.attack } : {}),
                }),
              ),
          },
        },
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close: vi.fn(), disableClose: false } },
      ],
    });
    const fixture = TestBed.createComponent(CastSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const settle = async () => {
      await fixture.whenStable();
      fixture.detectChanges();
      await fixture.whenStable();
      fixture.detectChanges();
    };
    const pick = (scope: Element, label: string) => {
      const r = Array.from(scope.querySelectorAll<HTMLInputElement>('input[type=radio]')).find(
        (x) => flat(x.closest('label')).includes(label),
      )!;
      r.checked = true;
      r.dispatchEvent(new Event('change'));
      fixture.detectChanges();
    };
    const button = (text: string) =>
      Array.from(el.querySelectorAll('button')).find((b) => flat(b).includes(text));
    const tick = (label: string) => {
      const box = Array.from(
        el.querySelectorAll<HTMLInputElement>('app-metamagic-picker input[type=checkbox]'),
      ).find((c) => flat(c.closest('label')).includes(label))!;
      box.checked = true;
      box.dispatchEvent(new Event('change'));
      fixture.detectChanges();
    };
    return { el, fixture, settle, pick, button, tick };
  }

  beforeEach(() => castSpell.mockReset());

  it('sends beyondReach for the target the player marks "Além do alcance"', async () => {
    castSpell.mockResolvedValue({
      encounter: encounter(),
      cast: create(SpellCastSchema, { spellKey: 'spell:ray-of-frost', targets: [] }),
      summoned: [],
    });
    const { el, fixture, settle, pick, button } = open({ theatre: true });
    await settle();
    pick(el.querySelector('app-cast-targets')!, 'Goblin 1');
    const group = el.querySelector('[role="radiogroup"][aria-label^="Distância de"]')!;
    expect(flat(group)).toMatch(/Ao alcance.*Além do alcance/);
    const beyond = Array.from(group.querySelectorAll<HTMLElement>('[role="radio"]')).find((r) =>
      flat(r).includes('Além do alcance'),
    )!;
    beyond.click();
    fixture.detectChanges();
    button('Conjurar Raio de Gelo')!.click();
    await settle();
    expect(castSpell.mock.calls[0][5]).toEqual([
      { combatantId: 'g1', darts: 0, beyondReach: true },
    ]);
  });

  it('sends no mark for a target left "Ao alcance"', async () => {
    castSpell.mockResolvedValue({
      encounter: encounter(),
      cast: create(SpellCastSchema, { spellKey: 'spell:ray-of-frost', targets: [] }),
      summoned: [],
    });
    const { el, settle, pick, button } = open({ theatre: true });
    await settle();
    pick(el.querySelector('app-cast-targets')!, 'Goblin 1');
    button('Conjurar Raio de Gelo')!.click();
    await settle();
    expect(castSpell.mock.calls[0][5]).toEqual([{ combatantId: 'g1', darts: 0 }]);
  });

  it('asks nothing on a grid combat, nor for a spell attack', async () => {
    for (const o of [{ theatre: false }, { theatre: true, attack: SpellAttackType.RANGED }]) {
      const { el, settle, pick } = open(o);
      await settle();
      pick(el.querySelector('app-cast-targets')!, 'Goblin 1');
      expect(el.querySelector('[aria-label^="Distância de"]')).toBeNull();
    }
  });

  it('asks nothing for an area spell in a theatre combat, though the server sends no area shape (#1475)', async () => {
    const asked = async (target: SpellTargetKind) => {
      const { el, settle, pick } = open({ theatre: true, target });
      await settle();
      pick(el.querySelector('app-cast-targets')!, 'Goblin 1');
      return el.querySelector('[aria-label^="Distância de"]') !== null;
    };
    expect(await asked(SpellTargetKind.AREA)).toBe(false);
    expect(await asked(SpellTargetKind.CREATURE)).toBe(true);
  });

  it('words the touch mark by the range Distant Spell doubles (#1103)', async () => {
    const { el, settle, pick, tick } = open({
      theatre: true,
      range: SpellRangeKind.TOUCH,
      distant: true,
    });
    await settle();
    pick(el.querySelector('app-cast-targets')!, 'Goblin 1');
    const group = () => flat(el.querySelector('[aria-label^="Distância de"]'));
    expect(group()).toContain('A mais de 1,5 m');
    tick('Magia Distante');
    expect(group()).toContain('A mais de 9 m');
    expect(group()).not.toContain('A mais de 1,5 m');
  });
});
