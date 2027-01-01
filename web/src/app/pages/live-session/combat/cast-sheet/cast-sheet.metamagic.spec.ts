import { type MessageInitShape, create } from '@bufbuild/protobuf';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantSide,
  CombatantState,
  SpellCastSchema,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  ActionEconomy,
  MetamagicOptionSchema,
  SpellDetailsSchema,
  SpellRangeKind,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { CastSheet, type CastSheetData } from './cast-sheet';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';

const flat = (n: Element | null | undefined) =>
  n?.textContent?.replace(/\s+/g, ' ').trim().replace(/ /g, ' ') ?? '';

/** The blocks of a row, each on its own line as the browser draws them. */
/** What a block says, without the name of its icon. */
const said = (n: Element | null | undefined) => {
  const copy = n?.cloneNode(true) as Element | undefined;
  copy?.querySelectorAll('mat-icon').forEach((icon) => icon.remove());
  return flat(copy);
};

const lines = (n: Element | null | undefined) =>
  Array.from(n?.children ?? [], (c) => {
    const copy = c.cloneNode(true) as Element;
    copy.querySelectorAll('mat-icon').forEach((icon) => icon.remove());
    return flat(copy);
  }).join(' ');

const option = (key: string, namePt: string, cost: number, why = '') =>
  create(MetamagicOptionSchema, {
    key,
    namePt,
    cost,
    summaryPt: `${namePt}: efeito`,
    allowed: why === '',
    disabledReasonPt: why,
  });

const reach = (id: string, label: string, feet: number) =>
  create(TargetInReachSchema, {
    combatantId: id,
    label,
    state: CombatantState.UNHURT,
    distanceFt: feet,
  });

const castSpell = vi.fn();
const close = vi.fn();

function sheet(
  over: {
    points?: { left: number; total: number } | null;
    options?: CastSheetData['metamagic'];
    /** A target between the range and the doubled range (120 ft, Hold Person at 60 ft) and one beyond both (130 ft). */
    holdPerson?: boolean;
    targets?: ReturnType<typeof reach>[];
    people?: ReturnType<typeof combatant>[];
    side?: CombatantSide;
    details?: MessageInitShape<typeof SpellDetailsSchema>;
  } = {},
) {
  TestBed.resetTestingModule();
  const nael = combatant({
    id: 'n',
    label: 'Nael',
    mine: true,
    characterId: 'nc',
    side: over.side,
  });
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
      targets: over.holdPerson
        ? [
            create(TargetInReachSchema, { ...reach('g1', 'Goblin 1', 120), tooFar: true }),
            create(TargetInReachSchema, {
              ...reach('g2', 'Goblin 2', 130),
              tooFar: true,
              tooFarDistant: true,
            }),
          ]
        : (over.targets ?? [reach('g1', 'Goblin 1', 20), reach('g2', 'Goblin 2', 25)]),
    }),
    shieldFree: null,
    shieldName: '',
    attackBonus: 0,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state: {
      encounter: signal(encounter({ combatants: [nael, ...(over.people ?? [])] })),
      apply: vi.fn(),
    },
    metamagic: over.options ?? [
      option('feature:metamagic-twinned-spell', 'Magia Duplicada', 1),
      option(
        'feature:metamagic-careful-spell',
        'Magia Cuidadosa',
        1,
        'O Raio de Gelo não pede teste de resistência.',
      ),
    ],
    sorceryPoints: over.points === undefined ? { left: 5, total: 5 } : over.points,
  } as unknown as CastSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: CombatClient, useValue: fakeCombatClient({ castSpell }) },
      {
        provide: SpellCatalog,
        useValue: {
          details: () =>
            Promise.resolve(
              create(
                SpellDetailsSchema,
                over.holdPerson
                  ? { range: { kind: SpellRangeKind.RANGED, distanceFt: 60 } }
                  : (over.details ?? {}),
              ),
            ),
        },
      },
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close, disableClose: false } },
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
  const button = (text: string) =>
    Array.from(el.querySelectorAll('button')).find((b) => flat(b).includes(text));
  const meta = () => el.querySelector('app-metamagic-picker');
  const check = (label: string) => {
    const box = Array.from(meta()!.querySelectorAll<HTMLInputElement>('input[type=checkbox]')).find(
      (c) => flat(c.closest('label')).includes(label),
    )!;
    box.checked = !box.checked;
    box.dispatchEvent(new Event('change'));
    fixture.detectChanges();
  };
  const pickRadio = (scope: Element, label: string) => {
    const r = Array.from(scope.querySelectorAll<HTMLInputElement>('input[type=radio]')).find((x) =>
      flat(x.closest('label')).includes(label),
    )!;
    r.checked = true;
    r.dispatchEvent(new Event('change'));
    fixture.detectChanges();
  };
  return { fixture, el, settle, button, meta, check, pickRadio };
}

describe('CastSheet: Metamagic (PM-07c 11)', () => {
  beforeEach(() => {
    castSpell.mockReset();
    close.mockReset();
  });

  it('lists only the known options with their cost, the one the spell does not take greyed with the reason', async () => {
    const { el, settle, meta } = sheet();
    await settle();
    expect(flat(meta()?.querySelector('h3'))).toBe(
      'Metamagia · 2 opções conhecidas · Pontos de Feitiçaria: 5 de 5',
    );
    const rows = Array.from(meta()!.querySelectorAll('.opt__text'), lines);
    expect(rows[0]).toContain('Magia Duplicada');
    expect(rows[0]).toContain('1 ponto');
    expect(rows[1]).toContain('Magia Cuidadosa');
    expect(rows[1]).toContain('O Raio de Gelo não pede teste de resistência.');
    const boxes = meta()!.querySelectorAll<HTMLInputElement>('input[type=checkbox]');
    expect(boxes[0].disabled).toBe(false);
    expect(boxes[1].disabled).toBe(true);
    expect(el.textContent).not.toContain('Magia Potencializada');
  });

  it('names who is down with the word among the creatures Careful Spell protects', async () => {
    const down = create(TargetInReachSchema, {
      combatantId: 'b',
      label: 'Brisa',
      distanceFt: 20,
      state: CombatantState.DOWN,
    });
    const { settle, check, meta } = sheet({
      targets: [down, reach('g1', 'Goblin 1', 25)],
      people: [combatant({ id: 'b', label: 'Brisa', state: CombatantState.DOWN })],
      options: [option('feature:metamagic-careful-spell', 'Magia Cuidadosa', 1)],
    });
    await settle();
    check('Magia Cuidadosa');
    const names = Array.from(meta()!.querySelectorAll('.careful .check'), (l) => flat(l).trim());
    expect(names).toEqual(['Brisa (Caída)', 'Goblin 1']);
  });

  it('shows no Metamagic at all for a caster that knows none', async () => {
    const { meta, settle } = sheet({ options: [] });
    await settle();
    expect(meta()).toBeNull();
  });

  it('shows what was chosen, the cost on the button and what is missing (the second target of Twinned Spell)', async () => {
    const { el, settle, check, button } = sheet();
    await settle();
    check('Magia Duplicada');
    expect(flat(el.querySelector('.mm__line'))).toBe('Você escolheu: Magia Duplicada (1 ponto).');
    // The cast button names the cost; it waits for the spell's own target first.
    expect(button('Conjurar e gastar 1 ponto')).toBeTruthy();
    expect(button('Conjurar Raio de Gelo')).toBeUndefined();
    expect(said(el.querySelector('.missing'))).toBe('Escolha o alvo.');
  });

  it('casts with the option and the second target, and says what it spent and what is left', async () => {
    castSpell.mockResolvedValue({
      encounter: encounter(),
      cast: create(SpellCastSchema, {
        spellKey: 'spell:ray-of-frost',
        metamagicKeys: ['feature:metamagic-twinned-spell'],
        sorceryPointsSpent: 1,
        targets: [],
      }),
      summoned: [],
    });
    const { el, settle, check, button, pickRadio } = sheet();
    await settle();
    check('Magia Duplicada');
    pickRadio(el.querySelector('app-cast-targets')!, 'Goblin 1');
    // The second target is another creature than the first.
    const second = el.querySelector('app-metamagic-picker app-resource-pick')!;
    expect(flat(second)).toContain('Goblin 2');
    expect(flat(second)).not.toContain('Goblin 1');
    expect(said(el.querySelector('.missing'))).toBe('Escolha o segundo alvo da Magia Duplicada.');
    pickRadio(second, 'Goblin 2');
    expect(el.querySelector('.missing')).toBeNull();
    button('Conjurar e gastar 1 ponto')!.click();
    await settle();
    const args = castSpell.mock.calls[0];
    expect(args[3]).toBe('spell:ray-of-frost');
    expect(args[4]).toBeNull();
    expect(args[5]).toEqual([{ combatantId: 'g1', darts: 0 }]);
    expect(args[11]).toEqual([
      {
        key: 'feature:metamagic-twinned-spell',
        targetIds: ['g2'],
        carefulIds: [],
        heightenedId: '',
      },
    ]);
    expect(flat(el)).toContain('Magia Duplicada · gastou 1 ponto de feitiçaria (restam 4 de 5).');
  });

  it('lists the targets by the doubled range once Distant Spell is chosen (#1103)', async () => {
    const { el, settle, check, pickRadio } = sheet({
      holdPerson: true,
      options: [option('feature:metamagic-distant-spell', 'Magia Distante', 1)],
    });
    await settle();
    const targets = el.querySelector('app-cast-targets')!;
    const radio = (label: string) =>
      Array.from(targets.querySelectorAll<HTMLInputElement>('input[type=radio]')).find((x) =>
        flat(x.closest('label')).includes(label),
      )!;
    expect(radio('Goblin 1').disabled).toBe(true);
    expect(flat(radio('Goblin 1').closest('label'))).toContain('Longe demais: alcance de 18 m');
    check('Magia Distante');
    expect(radio('Goblin 1').disabled).toBe(false);
    expect(radio('Goblin 2').disabled).toBe(true);
    expect(flat(radio('Goblin 2').closest('label'))).toContain(
      'Longe demais, mesmo com Magia Distante',
    );
    pickRadio(targets, 'Goblin 1');
    expect(radio('Goblin 1').checked).toBe(true);
  });

  it('"Sem Metamagia" unmarks the option and the cast goes without it', async () => {
    const { el, settle, check, button } = sheet();
    await settle();
    check('Magia Duplicada');
    button('Sem Metamagia')!.click();
    await settle();
    expect(flat(el.querySelector('.mm__line'))).toBe('');
    expect(button('Conjurar Raio de Gelo')).toBeTruthy();
    expect(button('Sem Metamagia')).toBeUndefined();
  });

  it('greys the other options with the reason once one is marked, except Empowered Spell', async () => {
    const { meta, settle, check } = sheet({
      options: [
        option('feature:metamagic-twinned-spell', 'Magia Duplicada', 1),
        option('feature:metamagic-heightened-spell', 'Magia Aumentada', 3),
        option('feature:metamagic-empowered-spell', 'Magia Potencializada', 1),
      ],
    });
    await settle();
    check('Magia Duplicada');
    const rows = Array.from(meta()!.querySelectorAll('.opt__text'), lines);
    expect(rows[1]).toContain('Só uma opção por magia');
    expect(rows[2]).not.toContain('Só uma opção por magia');
  });

  it('says the points are not enough instead of casting, and sends nothing', async () => {
    const { el, settle, check, button, pickRadio } = sheet({
      points: { left: 0, total: 5 },
      options: [option('feature:metamagic-twinned-spell', 'Magia Duplicada', 1)],
    });
    await settle();
    check('Magia Duplicada');
    pickRadio(el.querySelector('app-cast-targets')!, 'Goblin 1');
    expect(said(el.querySelector('.missing'))).toBe(
      'Faltam pontos de feitiçaria: custa 1 ponto e você tem 0.',
    );
    button('Conjurar e gastar 1 ponto')!.click();
    await settle();
    expect(castSpell).not.toHaveBeenCalled();
  });
});

describe("CastSheet: the caster's side (#1925)", () => {
  const ally = (id: string, label: string) => combatant({ id, label, side: CombatantSide.PARTY });
  const open = (targets: ReturnType<typeof reach>[], over: Record<string, unknown> = {}) =>
    sheet({
      side: CombatantSide.PARTY,
      people: [
        ally('b', 'Brisa'),
        ally('t', 'Toren'),
        combatant({ id: 'g1', label: 'Goblin 1' }),
        combatant({ id: 'g2', label: 'Goblin 2' }),
      ],
      targets,
      ...over,
    });
  const foes = [reach('g1', 'Goblin 1', 20), reach('g2', 'Goblin 2', 25)];
  const friends = [reach('b', 'Brisa', 5), reach('t', 'Toren', 5)];

  it('heads its own side in the list of targets, and in the second one of Twinned Spell', async () => {
    const { el, settle, check, pickRadio } = open([...foes, ...friends]);
    await settle();
    const targets = el.querySelector('app-cast-targets')!;
    expect(targets.textContent).toContain('Do seu lado');
    check('Magia Duplicada');
    // The first of its side is the first target: the heading goes to the next one.
    pickRadio(targets, 'Brisa');
    const second = el.querySelector('app-metamagic-picker app-resource-pick')!;
    expect(second.textContent).toContain('Do seu lado');
    expect(second.querySelectorAll('.side--end').length).toBe(1);
  });

  it('heads a save spell that lists only allies', async () => {
    const { el, settle } = open(friends, { details: { save: {} } });
    await settle();
    expect(el.querySelector('app-cast-targets')!.textContent).toContain('Do seu lado');
  });
});
