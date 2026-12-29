import { create } from '@bufbuild/protobuf';
import { signal } from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackDistance,
  PendingDamageStatus,
  SpellCastSchema,
  SpellTargetsSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import {
  ActionEconomy,
  SpellAttackType,
  SpellDetailsSchema,
  SpellRangeKind,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { CastSheet, type CastSheetData } from './cast-sheet';

// A spell that rolls to hit, in a combat without a map: one line per chosen target (nm-05 state 12).
const { BESIDE, IN_REACH, BEYOND } = AttackDistance;
const flat = (n: Element | null | undefined) => n?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
const near = { effect: RollMode.DISADVANTAGE, textPt: 'Um inimigo a 1,5 m: desvantagem' };
const open = create(TargetInReachSchema, {
  combatantId: 'g1',
  label: 'Goblin 1',
  atDistance: [{ distance: IN_REACH }, { distance: BEYOND }],
});
const beside = create(TargetInReachSchema, {
  combatantId: 'g2',
  label: 'Goblin 2',
  beside: true,
  rollMode: RollMode.DISADVANTAGE,
  atDistance: [{ distance: BESIDE, rollMode: RollMode.DISADVANTAGE, sources: [near] }],
});

function setup(over: Partial<CastSheetData> = {}) {
  TestBed.resetTestingModule();
  const castSpell = vi.fn().mockResolvedValue({
    encounter: encounter(),
    cast: create(SpellCastSchema, { spellKey: 'spell:fire-bolt', targets: [] }),
    summoned: [],
  });
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 'n',
    round: 2,
    spellKey: 'spell:fire-bolt',
    name: 'Raio de Fogo',
    level: 0,
    concentration: false,
    economy: ActionEconomy.ACTION,
    slots: [],
    usage: [],
    pact: null,
    targets: create(SpellTargetsSchema, {
      spellKey: 'spell:fire-bolt',
      maxTargets: 1,
      targets: [open, beside],
      distances: [
        { distance: IN_REACH, fromFt: 0, toFt: 120 },
        { distance: BEYOND, fromFt: 120, toFt: 0 },
      ],
    }),
    shieldFree: null,
    shieldName: '',
    attackBonus: 5,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state: {
      encounter: signal(
        encounter({ combatants: [combatant({ id: 'n', label: 'Nael', mine: true })] }),
      ),
      apply: vi.fn(),
      passedAlone: () => false,
    },
    theatre: true,
    ...over,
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
                range: { kind: SpellRangeKind.RANGED, distanceFt: 120 },
                attackType: SpellAttackType.RANGED,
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
  };
  const choose = (label: string) => {
    const r = Array.from(el.querySelectorAll<HTMLInputElement>('app-cast-targets input')).find(
      (x) => flat(x.closest('label')).includes(label),
    )!;
    r.checked = true;
    r.dispatchEvent(new Event('change'));
    fixture.detectChanges();
  };
  const button = (text: string) =>
    Array.from(el.querySelectorAll('button')).find((b) => flat(b).includes(text))!;
  const ray = (label: string) => {
    el.querySelector<HTMLButtonElement>(`[aria-label="Pôr um raio em ${label}"]`)!.click();
    fixture.detectChanges();
  };
  return { el, settle, choose, button, castSpell, fixture, ray };
}

describe('CastSheet: the distance of the target without a map', () => {
  it('asks under the chosen target and sends it with the cast', async () => {
    const s = setup();
    await s.settle();
    s.choose('Goblin 1');
    expect(flat(s.el.querySelector('app-distance-row [role="status"]'))).toBe('Até 36 m.');
    s.button('Conjurar e rolar no app').click();
    await s.settle();
    expect(s.castSpell.mock.calls[0][5]).toEqual([
      { combatantId: 'g1', darts: 0, distance: IN_REACH },
    ]);
  });

  it('turns the roll off beyond the range', async () => {
    const s = setup();
    await s.settle();
    s.choose('Goblin 1');
    Array.from(s.el.querySelectorAll<HTMLElement>('app-distance-row [role="radio"]'))[1].click();
    s.fixture.detectChanges();
    const roll = s.button('Conjurar e rolar no app');
    expect(roll.getAttribute('aria-disabled')).toBe('true');
    expect(roll.getAttribute('aria-describedby')).toBe(
      s.el.querySelector('app-distance-row [role="status"]')!.id,
    );
    roll.click();
    await s.settle();
    expect(s.castSpell).not.toHaveBeenCalled();
  });

  it('says the two are together and takes the d20 from that entry', async () => {
    const s = setup();
    await s.settle();
    s.choose('Goblin 2');
    expect(flat(s.el.querySelector('app-distance-row'))).toContain('Vocês estão juntos');
    expect(flat(s.el.querySelector('app-roll-mode-picker'))).toContain(
      'Um inimigo a 1,5 m: desvantagem',
    );
    expect(s.el.querySelector('app-multi-roll')).not.toBeNull();
  });
});

describe('CastSheet: after a lost answer', () => {
  it('stays as it was sent when another distance is picked and the options change', async () => {
    const live = signal(
      create(SpellTargetsSchema, {
        spellKey: 'spell:fire-bolt',
        maxTargets: 1,
        targets: [open, beside],
        distances: [
          { distance: IN_REACH, fromFt: 0, toFt: 120 },
          { distance: BEYOND, fromFt: 120, toFt: 0 },
        ],
      }),
    );
    const s = setup({ targets: live(), liveTargets: () => live() });
    await s.settle();
    s.choose('Goblin 1');
    s.castSpell.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    s.button('Conjurar e rolar no app').click();
    await s.settle();
    Array.from(s.el.querySelectorAll<HTMLElement>('app-distance-row [role="radio"]'))[1].click();
    await s.settle();
    live.set({ ...live(), targets: [beside] });
    await s.settle();
    expect(flat(s.el.querySelector('app-cast-targets'))).toContain('Goblin 1');
    const chosen = s.el.querySelector<HTMLInputElement>('app-cast-targets input:checked');
    expect(flat(chosen!.closest('label'))).toContain('Goblin 1');
  });

  it('trims the picks when the person takes a lower slot', async () => {
    const s = setup({
      spellKey: 'spell:two-bolts',
      level: 1,
      slots: [
        { level: 1, total: 2, free: 2 },
        { level: 2, total: 2, free: 2 },
      ],
      targets: create(SpellTargetsSchema, {
        spellKey: 'spell:two-bolts',
        maxTargets: 1,
        extraTargetPerLevel: true,
        targets: [open, { ...open, combatantId: 'g3', label: 'Goblin 3' }],
        distances: [{ distance: IN_REACH, fromFt: 0, toFt: 120 }],
      }),
    } as unknown as Partial<CastSheetData>);
    await s.settle();
    const slot = async (at: number) => {
      s.el.querySelectorAll<HTMLInputElement>('app-slot-picker input')[at].click();
      await s.settle();
    };
    const ticked = () => s.el.querySelectorAll('app-cast-targets input:checked');
    await slot(1);
    s.choose('Goblin 1');
    s.choose('Goblin 3');
    s.castSpell.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    s.button('Conjurar e rolar no app').click();
    await s.settle();
    expect(ticked()).toHaveLength(2);
    expect(s.castSpell).toHaveBeenCalledTimes(1);
    await slot(0);
    s.button('Conjurar e rolar no app').click();
    await s.settle();
    expect(s.castSpell.mock.calls[1][5]).toHaveLength(1);
  });
});

describe('CastSheet: rays dealt without a map (nm-05 state 12)', () => {
  const targets = (marked: boolean) =>
    create(SpellTargetsSchema, {
      spellKey: 'spell:scorching-ray',
      maxTargets: 3,
      darts: [{ slotLevel: 2, darts: 3 }],
      targets: [marked ? { ...beside, combatantId: 'g1', label: 'Goblin 1' } : open, beside],
      distances: [
        { distance: IN_REACH, fromFt: 0, toFt: 120 },
        { distance: BEYOND, fromFt: 120, toFt: 0 },
      ],
    });
  const rays = (live = signal(targets(false))) => ({
    live,
    over: {
      spellKey: 'spell:scorching-ray',
      name: 'Raio Ardente',
      level: 2,
      slots: [{ level: 2, total: 2, free: 2 }],
      targets: live(),
      liveTargets: () => live(),
    } as unknown as Partial<CastSheetData>,
  });
  const box = (s: ReturnType<typeof setup>) =>
    Array.from(s.el.querySelectorAll('app-ray-mode')).map(flat);

  it('shows the mode and a typed die for several rays at one target', async () => {
    const s = setup(rays().over);
    await s.settle();
    s.ray('Goblin 2');
    s.ray('Goblin 2');
    s.ray('Goblin 2');
    expect(flat(s.el.querySelector('app-roll-mode-picker'))).toContain(
      'Um inimigo a 1,5 m: desvantagem',
    );
    expect(s.button('Digitar o resultado')).toBeDefined();
  });

  it('has a typed die for several rays on a map too, and no new boxes', async () => {
    const { over } = rays();
    const s = setup({
      ...over,
      theatre: false,
      targets: create(SpellTargetsSchema, {
        spellKey: 'spell:scorching-ray',
        maxTargets: 3,
        darts: [{ slotLevel: 2, darts: 3 }],
        targets: [open, { ...beside, beside: false, atDistance: [] }],
      }),
      liveTargets: undefined,
    });
    await s.settle();
    s.ray('Goblin 1');
    s.ray('Goblin 2');
    s.ray('Goblin 2');
    expect(s.el.querySelector('app-ray-mode')).toBeNull();
    expect(s.button('Digitar o resultado')).toBeDefined();
  });

  it('names the list of circumstances by the suggested mode, not the one picked', async () => {
    // The master reads chips for the one beside too, so the list has "Junto".
    const base = targets(false);
    const list = create(SpellTargetsSchema, {
      spellKey: base.spellKey,
      maxTargets: 3,
      darts: base.darts,
      targets: base.targets,
      distances: [{ distance: BESIDE, fromFt: 0, toFt: 5 }, ...base.distances],
    });
    const s = setup({ ...rays().over, master: true, targets: list, liveTargets: () => list });
    await s.settle();
    s.ray('Goblin 1');
    s.ray('Goblin 2');
    Array.from(s.el.querySelectorAll<HTMLInputElement>('app-roll-mode-picker .radio input'))
      .find((i) => flat(i.closest('label')).includes('Vantagem'))!
      .click();
    s.fixture.detectChanges();
    expect(box(s)[1]).toContain('Vantagem · ');
    expect(
      s.el.querySelectorAll('app-ray-mode')[1].querySelector('ul')!.getAttribute('aria-label'),
    ).toBe('Por que o app sugere Desvantagem');
  });

  it('says each target its own mode, sources and dice', async () => {
    const s = setup(rays().over);
    await s.settle();
    s.ray('Goblin 1');
    s.ray('Goblin 2');
    s.ray('Goblin 2');
    expect(box(s)).toHaveLength(2);
    expect(box(s)[0]).toContain('Normal sugerido · 1d20');
    expect(box(s)[1]).toContain('Desvantagem sugerido · 2 pares');
    expect(box(s)[1]).toContain('Um inimigo a 1,5 m: desvantagem');
    expect(s.button('Digitar o resultado')).toBeDefined();
  });

  it('follows a mark made while it is open', async () => {
    const { live, over } = rays();
    const s = setup(over);
    await s.settle();
    s.ray('Goblin 1');
    expect(s.el.querySelector('app-multi-roll')).toBeNull();
    live.set(targets(true));
    await s.settle();
    expect(flat(s.el.querySelector('app-distance-row'))).toContain('Vocês estão juntos');
    expect(box(s)).toHaveLength(0);
    expect(flat(s.el.querySelector('app-roll-mode-picker'))).toContain(
      'Um inimigo a 1,5 m: desvantagem',
    );
  });
});

describe('CastSheet: what a mark leaves typed', () => {
  const list = (marked: boolean, mode = RollMode.NORMAL) =>
    create(SpellTargetsSchema, {
      spellKey: 'spell:fire-bolt',
      maxTargets: 1,
      targets: [
        marked
          ? create(TargetInReachSchema, {
              combatantId: 'g1',
              label: 'Goblin 1',
              beside: true,
              rollMode: mode,
              atDistance: [{ distance: BESIDE, rollMode: mode }],
            })
          : open,
      ],
      distances: [{ distance: IN_REACH, fromFt: 0, toFt: 120 }],
    });
  function live() {
    const targets = signal(list(false));
    const s = setup({ targets: targets(), liveTargets: () => targets() });
    const type = (value: string) => {
      s.button('Digitar o resultado').click();
      s.fixture.detectChanges();
      const field = s.el.querySelector<HTMLInputElement>('app-roll-picker input')!;
      field.value = value;
      field.dispatchEvent(new Event('input'));
      s.fixture.detectChanges();
    };
    const typed = () => s.el.querySelector<HTMLInputElement>('app-roll-picker input')?.value;
    const mark = async (mode?: RollMode) => {
      targets.set(list(true, mode));
      await s.settle();
    };
    return { ...s, type, typed, mark };
  }

  it('keeps the typed d20 when the number of d20 stays', async () => {
    const s = live();
    await s.settle();
    s.choose('Goblin 1');
    s.type('12');
    await s.mark();
    expect(flat(s.el.querySelector('app-distance-row'))).toContain('Vocês estão juntos');
    expect(s.typed()).toBe('12');
  });

  it('drops the typed d20 when the roll becomes two', async () => {
    const s = live();
    await s.settle();
    s.choose('Goblin 1');
    s.type('12');
    await s.mark(RollMode.DISADVANTAGE);
    expect(s.el.querySelector('app-multi-roll')).not.toBeNull();
    expect(s.el.querySelector('app-roll-picker')).toBeNull();
  });

  it('changes nothing of the sheet once the cast is rolled: the typed damage stays', async () => {
    const s = live();
    s.castSpell.mockResolvedValue({
      encounter: encounter(),
      cast: create(SpellCastSchema, {
        spellKey: 'spell:fire-bolt',
        targets: [],
        pendingDamages: [
          {
            id: 'p1',
            targetId: 'g1',
            status: PendingDamageStatus.AWAITING_ROLL,
            diceCount: 1,
            diceSides: 10,
            castId: 'x',
          },
        ],
      }),
      summoned: [],
    });
    await s.settle();
    s.choose('Goblin 1');
    s.button('Conjurar e rolar no app').click();
    await s.settle();
    s.type('7');
    await s.mark(RollMode.DISADVANTAGE);
    expect(s.typed()).toBe('7');
  });
});

describe('CastSheet: the options being read again', () => {
  it('says so over the subtitle and offers no roll, until they are read', async () => {
    const reading = signal(false);
    const s = setup({ reading: () => (reading() ? 'Lendo as suas opções…' : '') });
    await s.settle();
    const status = s.el.querySelector('#cast-reading')!;
    expect(status.getAttribute('role')).toBe('status');
    expect(flat(status)).toBe('');
    reading.set(true);
    await s.settle();
    expect(flat(status)).toContain('Lendo as suas opções…');
    expect(s.el.querySelector('.frame__body #cast-reading')).toBeNull();
    expect(s.el.querySelector('.frame__sub')!.classList).toContain('frame__sub--under');
    const off = () =>
      Array.from(s.el.querySelectorAll('app-roll-picker button')).filter((b) =>
        b.getAttribute('aria-describedby')?.includes('cast-reading'),
      );
    expect(off().length).toBeGreaterThan(0);
    reading.set(false);
    await s.settle();
    expect(flat(status)).toBe('');
    expect(s.el.querySelector('.frame__sub')!.classList).not.toContain('frame__sub--under');
    expect(off()).toHaveLength(0);
  });

  it('turns the typed rays off without a line of its own under them', async () => {
    const reading = signal(false);
    const over = {
      spellKey: 'spell:scorching-ray',
      level: 2,
      slots: [{ level: 2, total: 2, free: 2 }],
      targets: create(SpellTargetsSchema, {
        spellKey: 'spell:scorching-ray',
        maxTargets: 3,
        darts: [{ slotLevel: 2, darts: 3 }],
        targets: [open],
      }),
      reading: () => (reading() ? 'Lendo as suas opções…' : ''),
    } as unknown as Partial<CastSheetData>;
    const s = setup(over);
    await s.settle();
    s.ray('Goblin 1');
    s.ray('Goblin 1');
    s.ray('Goblin 1');
    s.button('Digitar o resultado').click();
    await s.settle();
    for (const input of s.el.querySelectorAll<HTMLInputElement>('app-ray-roll input')) {
      input.value = '12';
      input.dispatchEvent(new Event('input'));
    }
    reading.set(true);
    await s.settle();
    const confirm = s.button('Confirmar os 3 raios');
    expect(s.el.querySelector('app-ray-roll .missing')).toBeNull();
    expect(confirm.getAttribute('aria-disabled')).toBe('true');
    expect(confirm.getAttribute('aria-describedby')).toBe('cast-reading');
    confirm.click();
    await s.settle();
    expect(s.castSpell).not.toHaveBeenCalled();
    reading.set(false);
    await s.settle();
    confirm.click();
    await s.settle();
    expect(s.castSpell).toHaveBeenCalledTimes(1);
  });
});
