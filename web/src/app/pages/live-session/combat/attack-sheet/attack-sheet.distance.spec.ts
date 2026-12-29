import { create } from '@bufbuild/protobuf';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Code, ConnectError } from '@connectrpc/connect';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackDistance,
  AttackDistanceOptionSchema,
  AttackOutcome,
  CombatantKind,
  CombatantSide,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode, RollModeRequestStatus } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

// A combat without a map: the sheet says how far the target is (nm-04, nm-05).
const { BESIDE, IN_REACH, LONG, BEYOND } = AttackDistance;
const flat = (n: Element | null | undefined) => n?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
const bow = {
  key: 'equipment:crossbow',
  namePt: 'Besta leve',
  attackBonus: 6,
  rangeFt: 80,
  longRangeFt: 320,
  damage: '1d8 + 3',
  damageTypePt: 'perfurante',
  saveDc: 0,
  kind: 1,
  melee: false,
  thrown: false,
} as unknown as Attack;
const options = [
  [IN_REACH, 0, 80],
  [LONG, 80, 320],
  [BEYOND, 320, 0],
].map(([distance, fromFt, toFt]) => create(AttackDistanceOptionSchema, { distance, fromFt, toFt }));
const farther = { effect: RollMode.DISADVANTAGE, textPt: 'Além do alcance normal: desvantagem' };
const target = (id: string, label: string, beside = false) =>
  create(TargetInReachSchema, {
    combatantId: id,
    label,
    beside,
    atDistance: beside
      ? [{ distance: BESIDE, rollMode: RollMode.DISADVANTAGE }]
      : [
          { distance: IN_REACH, rollMode: RollMode.NORMAL },
          { distance: LONG, rollMode: RollMode.DISADVANTAGE, sources: [farther] },
          { distance: BEYOND, rollMode: RollMode.NORMAL },
        ],
  });

function setup(over: Partial<AttackSheetData> = {}) {
  const hero = combatant({
    id: 't',
    label: 'Ana',
    kind: CombatantKind.PLAYER,
    side: CombatantSide.PARTY,
    mine: true,
  });
  const enc = () =>
    encounter({
      currentCombatantId: 't',
      combatants: [
        hero,
        combatant({ id: 'g1', label: 'Goblin 1' }),
        combatant({ id: 'g2', label: 'Goblin 2' }),
      ],
    } as never);
  const state = new CombatState();
  state.apply(enc());
  const api = {
    rollAttack: vi.fn().mockResolvedValue({
      encounter: enc(),
      roll: {
        outcome: AttackOutcome.MISS,
        mode: RollMode.NORMAL,
        suggestedMode: RollMode.NORMAL,
        sources: [],
        d20: { diceCount: 1, diceSides: 20, faces: [3], modifier: 6, total: 9, countedIndex: 0 },
      },
    }),
    requestRollMode: vi.fn().mockResolvedValue({ encounter: enc(), request: { id: 'r' } }),
    cancelRollModeRequest: vi.fn(),
  };
  TestBed.resetTestingModule();
  const data: AttackSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 't',
    round: 1,
    attack: bow,
    targets: [target('g1', 'Goblin 1'), target('g2', 'Goblin 2')],
    distances: options,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state,
    ...over,
  };
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient(api) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const choose = (at = 0) => {
    el.querySelectorAll<HTMLInputElement>('.target input')[at].dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter' }),
    );
    fixture.detectChanges();
  };
  const chip = (name: string) => {
    Array.from(el.querySelectorAll<HTMLElement>('app-distance-row [role="radio"]'))
      .find((r) => flat(r).includes(name))!
      .click();
    fixture.detectChanges();
  };
  const button = (name: string) =>
    Array.from(el.querySelectorAll('button')).find((b) => flat(b).includes(name))!;
  const line = () => el.querySelector('app-distance-row [role="status"]');
  const chosen = () => flat(el.querySelector('app-distance-row [aria-checked="true"]'));
  const roll = async (name = 'Rolar no app') => {
    button(name).click();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  return { data, fixture, el, api, choose, chip, button, line, chosen, roll };
}

describe('AttackSheet: the distance of the target without a map', () => {
  it('draws the chips of the target, opens "Ao alcance" and sends it', async () => {
    const s = setup();
    s.choose();
    expect(
      s.el.querySelector('app-distance-row [role="radiogroup"]')!.getAttribute('aria-label'),
    ).toBe('Distância de Goblin 1');
    expect(s.chosen()).toBe('checkAo alcance');
    expect(flat(s.line())).toBe('Até 24 m.');
    expect(
      s.el.querySelector('app-distance-row [role="radiogroup"]')!.getAttribute('aria-describedby'),
    ).toBe(s.line()!.id);
    await s.roll();
    expect(s.api.rollAttack.mock.calls[0][11]).toMatchObject({ distance: IN_REACH });
  });

  it('swaps the sources, the d20 count and the button with the chip', async () => {
    const s = setup();
    s.choose();
    s.chip('Longe');
    expect(flat(s.line())).toBe('De 24 m a 96 m: desvantagem.');
    expect(flat(s.el.querySelector('app-roll-mode-picker'))).toContain(
      'Além do alcance normal: desvantagem',
    );
    await s.roll('Rolar 2d20 no app');
    expect(s.api.rollAttack.mock.calls[0][11]).toMatchObject({ distance: LONG });
  });

  it('turns both roll buttons off beyond the range, described by the line', async () => {
    const s = setup();
    s.choose();
    s.chip('Além');
    expect(flat(s.line())).toContain('Mais de 96 m: o ataque não chega.');
    for (const name of ['Rolar no app', 'Digitar o resultado']) {
      expect(s.button(name).getAttribute('aria-disabled')).toBe('true');
      expect(s.button(name).getAttribute('aria-describedby')).toBe(s.line()!.id);
    }
    await s.roll();
    expect(s.api.rollAttack).not.toHaveBeenCalled();
  });

  it('opens the choice anew for another target', () => {
    const s = setup();
    s.choose();
    s.chip('Longe');
    s.button('Trocar').click();
    s.fixture.detectChanges();
    s.choose(1);
    expect(s.chosen()).toBe('checkAo alcance');
  });

  it('tells a player beside the target instead of the chips, and sends beside', async () => {
    const s = setup({ targets: [target('g1', 'Goblin 1', true)] });
    s.choose();
    expect(s.el.querySelector('app-distance-row [role="radio"]')).toBeNull();
    expect(flat(s.el.querySelector('app-distance-row'))).toContain(
      'Vocês estão juntos, a até 1,5 m. Para se afastar, use “Gastar movimento”.',
    );
    await s.roll('Rolar 2d20 no app');
    expect(s.api.rollAttack.mock.calls[0][11]).toMatchObject({ distance: BESIDE });
  });

  it('has no row and sends nothing with no entries, or on an opportunity attack', async () => {
    const bare = setup({
      targets: [create(TargetInReachSchema, { combatantId: 'g1', label: 'Goblin 1' })],
    });
    bare.choose();
    const drawn = (el: HTMLElement) => {
      const found = el.querySelector('app-distance-row')!;
      return [flat(found), found.querySelectorAll('[role="radio"], mat-icon, [id]').length];
    };
    expect(drawn(bare.el)).toEqual(['', 0]);
    await bare.roll();
    expect(bare.api.rollAttack.mock.calls[0][11].distance).toBeUndefined();

    const s = setup({
      opportunity: { offerId: 'o', targetId: 'g1', targetLabel: 'Goblin 1', byMaster: false },
    });
    expect(drawn(s.el)).toEqual(['', 0]);
    await s.roll();
    expect(s.api.rollAttack.mock.calls[0][11].distance).toBeUndefined();
  });

  it('sends the distance picked for the attack a warlock gave up to the familiar', async () => {
    const s = setup({ asReaction: true, givenUpAttack: true });
    s.choose();
    s.chip('Longe');
    await s.roll('Rolar 2d20 no app');
    expect(s.api.rollAttack.mock.calls[0][11]).toMatchObject({ distance: LONG });
  });

  it('has no row and sends nothing on a reaction made by hand', async () => {
    // Five feet away: a reaction made by hand reaches it, so it can be picked.
    const near = { ...target('g1', 'Goblin 1'), distanceFt: 5 };
    const s = setup({ asReaction: true, targets: [near] });
    s.choose();
    expect(s.el.querySelector('app-distance-row [role="radio"]')).toBeNull();
    await s.roll();
    expect(s.api.rollAttack.mock.calls[0][11].distance).toBeUndefined();
  });

  it('asks the master for a mode from the distance chosen', async () => {
    const s = setup();
    s.choose();
    s.chip('Longe');
    Array.from(s.el.querySelectorAll<HTMLInputElement>('.radio input'))
      .find((i) => i.closest('label')!.textContent!.includes('Normal'))!
      .click();
    s.fixture.detectChanges();
    const reason = s.el.querySelector<HTMLInputElement>('.reason__field')!;
    reason.value = 'estou firme';
    reason.dispatchEvent(new Event('input'));
    s.fixture.detectChanges();
    s.button('Pedir ao mestre').click();
    await s.fixture.whenStable();
    expect(s.api.requestRollMode.mock.calls[0][8]).toBe(LONG);
  });
});

describe('AttackSheet: the pair an attack marked', () => {
  it('says it in the result, when the server says the two are now beside each other', async () => {
    const s = setup();
    const answer = await s.api.rollAttack();
    s.api.rollAttack.mockResolvedValue({ ...answer, nowBeside: true });
    s.choose();
    await s.roll();
    expect(flat(s.el.querySelector('[role="status"] app-beside-note'))).toContain(
      'Ana e Goblin 1 agora estão juntos.',
    );
  });
});

describe('AttackSheet: the ask to the master beyond the range', () => {
  it('turns "Pedir ao mestre" off too, described by the line', () => {
    const s = setup();
    s.choose();
    s.chip('Além');
    pickMode(s, 'Vantagem');
    const ask = s.button('Pedir ao mestre');
    expect(ask.getAttribute('aria-disabled')).toBe('true');
    expect(ask.getAttribute('aria-describedby')).toBe(s.line()!.id);
    ask.click();
    expect(s.api.requestRollMode).not.toHaveBeenCalled();
  });
});

describe('AttackSheet: an open sheet follows the marks', () => {
  function live() {
    const targets = signal([target('g1', 'Goblin 1')]);
    const s = setup({ live: () => ({ targets: targets(), distances: options }) });
    const mark = async (beside: boolean) => {
      targets.set([target('g1', 'Goblin 1', beside)]);
      s.fixture.detectChanges();
      await s.fixture.whenStable();
      s.fixture.detectChanges();
    };
    s.choose();
    return { ...s, mark };
  }

  it('puts the sentence in the chips place when marked, and takes it away when unmarked', async () => {
    const s = live();
    await s.mark(true);
    expect(s.el.querySelector('app-distance-row [role="radio"]')).toBeNull();
    expect(flat(s.el.querySelector('app-distance-row [aria-live="polite"]'))).toContain(
      'Vocês estão juntos',
    );
    expect(s.el.querySelector('app-multi-roll')).not.toBeNull();
    await s.mark(false);
    expect(s.chosen()).toBe('checkAo alcance');
    expect(s.el.querySelector('app-multi-roll')).toBeNull();
    await s.roll();
    expect(s.api.rollAttack.mock.calls[0][11]).toMatchObject({ distance: IN_REACH });
  });

  it('drops a choice whose entry went, and does not bring it back', async () => {
    const s = live();
    s.chip('Longe');
    await s.mark(true);
    await s.mark(false);
    expect(s.chosen()).toBe('checkAo alcance');
  });

  it('keeps the choice made while its entry stays', async () => {
    const s = live();
    s.chip('Longe');
    await s.mark(false);
    expect(s.chosen()).toBe('checkLonge');
  });

  it('keeps what it sent under a lost answer, so sending it again is the same roll', async () => {
    const s = live();
    s.api.rollAttack.mockRejectedValue(new Error('lost'));
    s.el.querySelector('.sheet__body')!.scrollTo = () => undefined;
    await s.roll();
    await s.mark(true);
    expect(s.el.querySelector('app-multi-roll')).toBeNull();
    await s.roll();
    const [first, second] = s.api.rollAttack.mock.calls;
    expect(second[6]).toBe(first[6]);
  });

  it('takes back a waiting request when the pair is marked', async () => {
    const s = live();
    s.api.requestRollMode.mockResolvedValue({
      encounter: s.data.state.encounter(),
      request: { id: 'r', status: RollModeRequestStatus.PENDING },
    });
    s.api.cancelRollModeRequest.mockResolvedValue(s.data.state.encounter());
    pickMode(s, 'Vantagem');
    s.button('Pedir ao mestre').click();
    await s.fixture.whenStable();
    s.fixture.detectChanges();
    await s.mark(true);
    expect(s.api.cancelRollModeRequest).toHaveBeenCalled();
  });
});

function pickMode(s: ReturnType<typeof setup>, mode: string): void {
  Array.from(s.el.querySelectorAll<HTMLInputElement>('.radio input'))
    .find((i) => i.closest('label')!.textContent!.includes(mode))!
    .click();
  s.fixture.detectChanges();
  const reason = s.el.querySelector<HTMLInputElement>('.reason__field')!;
  reason.value = 'estou firme';
  reason.dispatchEvent(new Event('input'));
  s.fixture.detectChanges();
}

describe('AttackSheet: a second tap on what took the list’s place', () => {
  /** A click with its place in the gesture: 1 is a new tap, 2 the second one, 0 a key or a screen reader. */
  const press = (s: ReturnType<typeof setup>, el: Element, detail: number) => {
    el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }));
    s.fixture.detectChanges();
  };
  /** A mouse or a finger on the row: the press, then the first click of the gesture. */
  const tapTarget = (s: ReturnType<typeof setup>) => {
    const row = s.el.querySelector('.target')!;
    row.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }));
    press(s, row, 1);
  };
  const far = (s: ReturnType<typeof setup>) =>
    Array.from(s.el.querySelectorAll('app-distance-row [role="radio"]')).find((r) =>
      flat(r).includes('Longe'),
    )!;

  it('presses nothing after a pointer pick', () => {
    const s = setup();
    tapTarget(s);
    press(s, far(s), 2);
    press(s, far(s), 3);
    expect(s.chosen()).toBe('checkAo alcance');
    press(s, s.button('Rolar no app'), 2);
    expect(s.api.rollAttack).not.toHaveBeenCalled();
  });

  it('counts a key or a screen reader press at once', () => {
    const s = setup();
    tapTarget(s);
    press(s, far(s), 0);
    expect(s.chosen()).toBe('checkLonge');
  });

  it('counts every click once a new tap began', () => {
    const s = setup();
    tapTarget(s);
    press(s, s.el.querySelector('.sheet__body')!, 1);
    press(s, far(s), 2);
    expect(s.chosen()).toBe('checkLonge');
  });

  it('holds nothing back after a pick by the keyboard', () => {
    const s = setup();
    s.choose();
    press(s, far(s), 2);
    expect(s.chosen()).toBe('checkLonge');
  });

  it('presses nothing outside the sheet’s body either: the head and the backdrop', () => {
    const s = setup();
    const backdrop = document.body.appendChild(document.createElement('div'));
    const closed = vi.fn();
    backdrop.addEventListener('click', closed);
    tapTarget(s);
    press(s, backdrop, 2);
    expect(closed).not.toHaveBeenCalled();
    s.fixture.destroy();
    press(s, backdrop, 2);
    expect(closed).toHaveBeenCalled();
    backdrop.remove();
  });

  it('keeps no mouse pick from a press it held back', () => {
    const s = setup();
    tapTarget(s);
    press(s, s.button('Trocar'), 1);
    const row = s.el.querySelector('.target')!;
    row.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }));
    press(s, row, 2);
    // A screen reader then clicks the radio alone: it chooses, and does not go on.
    press(s, row.querySelector('input')!, 0);
    expect(s.el.querySelector('.target')).not.toBeNull();
  });
});

describe('AttackSheet: another request after a lost answer, with the list unchanged', () => {
  // jsdom has no scrollTo: the sheet scrolls a refusal into view.
  const scrollTo = Element.prototype.scrollTo;
  beforeEach(() => (Element.prototype.scrollTo = () => undefined));
  afterEach(() => (Element.prototype.scrollTo = scrollTo));

  async function lost() {
    const s = setup();
    s.api.rollAttack.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    s.choose();
    await s.roll();
    return s;
  }

  it('sends another distance as another roll', async () => {
    const s = await lost();
    s.chip('Longe');
    await s.roll('Rolar 2d20 no app');
    const [first, other] = s.api.rollAttack.mock.calls;
    expect(other[11]).toMatchObject({ distance: LONG });
    expect(other[6]).not.toBe(first[6]);
  });

  it('sends another mode as another roll', async () => {
    const s = await lost();
    Array.from(s.el.querySelectorAll<HTMLElement>('app-roll-mode-picker .radio'))
      .find((r) => flat(r).includes('Desvantagem'))!
      .querySelector('input')!
      .click();
    s.fixture.detectChanges();
    const reason = s.el.querySelector<HTMLInputElement>('.reason__field')!;
    reason.value = 'está escuro';
    reason.dispatchEvent(new Event('input'));
    s.fixture.detectChanges();
    await s.roll('Rolar 2d20 no app');
    const [first, other] = s.api.rollAttack.mock.calls;
    expect(other[9]).toMatchObject({ mode: RollMode.DISADVANTAGE });
    expect(other[6]).not.toBe(first[6]);
  });
});
