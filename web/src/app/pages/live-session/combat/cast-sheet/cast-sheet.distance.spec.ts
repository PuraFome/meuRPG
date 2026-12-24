import { create } from '@bufbuild/protobuf';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackDistance,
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

  it('shows the mode and offers two d20 for a ray beside', async () => {
    const s = setup(rays().over);
    await s.settle();
    s.ray('Goblin 2');
    s.ray('Goblin 2');
    expect(flat(s.el.querySelector('app-roll-mode-picker'))).toContain(
      'Um inimigo a 1,5 m: desvantagem',
    );
    expect(s.el.querySelector('app-multi-roll')).not.toBeNull();
    expect(s.el.querySelector('app-roll-picker')).toBeNull();
  });

  it('says each target its own mode, sources and dice, with no typed die', async () => {
    const s = setup(rays().over);
    await s.settle();
    s.ray('Goblin 1');
    s.ray('Goblin 2');
    s.ray('Goblin 2');
    expect(box(s)).toHaveLength(2);
    expect(box(s)[0]).toContain('Normal sugerido · 1d20');
    expect(box(s)[1]).toContain('Desvantagem sugerido · 2 pares');
    expect(box(s)[1]).toContain('Um inimigo a 1,5 m: desvantagem');
    expect(s.button('Digitar o resultado')).toBeUndefined();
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
    expect(s.el.querySelector('app-multi-roll')).not.toBeNull();
  });
});
