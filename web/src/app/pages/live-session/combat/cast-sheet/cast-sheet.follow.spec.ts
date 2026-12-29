import { signal } from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CoverDegree,
  CoverSource,
  type SpellTargets,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { ActionEconomy, SpellAttackType } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { HeldRollAsked } from '../../../../core/held-rolls/held-roll-offer';
import { heldLucky } from '../../../../core/held-rolls/held-roll-testing';
import { flat } from '../../../../core/creatures/creatures-testing';
import { CastSheet, type CastSheetData } from './cast-sheet';

const list = (over: object = {}) =>
  ({
    spellKey: 'spell:fire-bolt',
    targets: [
      {
        combatantId: 'g',
        label: 'Goblin',
        state: 1,
        cover: CoverDegree.NONE,
        coverSource: CoverSource.UNSPECIFIED,
        tooFar: false,
        untargetable: false,
        distanceFt: 30,
        rollMode: RollMode.NORMAL,
        sources: [],
        ...over,
      },
    ],
    maxTargets: 1,
    darts: [],
    weaponBonuses: [],
    distances: [],
  }) as unknown as SpellTargets;

async function open() {
  const live = signal(list());
  const reading = signal(false);
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 'c',
    round: 1,
    spellKey: 'spell:fire-bolt',
    name: 'Raio de Fogo',
    level: 0,
    cantripDice: '1d10',
    economy: ActionEconomy.ACTION,
    slots: [],
    usage: [],
    pact: null,
    targets: live(),
    liveTargets: () => live(),
    reading: () => (reading() ? 'Lendo as suas opções…' : ''),
    shieldFree: null,
    attackBonus: 6,
    diceMode: DiceMode.PHYSICAL,
    preference: DicePreference.APP,
    state: {
      encounter: signal(encounter({ combatants: [combatant({ id: 'c', label: 'Mago' })] })),
      apply: vi.fn(),
    },
  } as unknown as CastSheetData;
  const bolt = {
    spell: { level: 0 },
    attackType: SpellAttackType.RANGED,
    healBySlotLevel: {},
    damage: [],
    higherLevel: [],
  };
  const castSpell = vi.fn((): Promise<unknown> => new Promise(() => {}));
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({ castSpell }) },
      { provide: SpellCatalog, useValue: { details: () => Promise.resolve(bolt) } },
    ],
  });
  const fixture = TestBed.createComponent(CastSheet);
  const el = fixture.nativeElement as HTMLElement;
  const draw = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  await draw();
  const radio = () => el.querySelector<HTMLInputElement>('app-cast-targets input')!;
  radio().click();
  await draw();
  const set = async (over: object) => {
    live.set(list(over));
    await draw();
  };
  const row = () => flat(el.querySelector('app-cast-targets .target'));
  const replace = async (targets: SpellTargets['targets']) => {
    live.set({ ...list(), targets });
    await draw();
  };
  const sheet = fixture.componentInstance as unknown as {
    caller: { cast(die: unknown): Promise<void> };
    ch: { far(): { targets: { distanceFt: number }[] } };
  };
  const read = async () => {
    reading.set(true);
    await draw();
  };
  return { el, set, radio, row, replace, sheet, castSpell, read };
}

describe('CastSheet: an open sheet follows the turn’s options', () => {
  it('follows the roll mode of the target', async () => {
    const t = await open();
    await t.set({
      rollMode: RollMode.ADVANTAGE,
      sources: [{ effect: RollMode.ADVANTAGE, textPt: 'Alvo Derrubado a 1,5 m: vantagem' }],
    });
    expect(flat(t.el)).toContain('Alvo Derrubado a 1,5 m: vantagem');
  });

  it("follows the target's distance", async () => {
    const t = await open();
    expect(t.row()).toContain('9,0 m');
    await t.set({ distanceFt: 60 });
    expect(t.row()).toContain('18,0 m');
  });

  it('blocks the row of a target that is out of reach now, and drops the pick', async () => {
    const t = await open();
    await t.set({ distanceFt: 600, tooFar: true });
    expect(t.radio().disabled).toBe(true);
    expect(t.radio().checked).toBe(false);
  });

  it('lists a target that appears', async () => {
    const t = await open();
    const [goblin] = list().targets;
    await t.replace([goblin, { ...goblin, combatantId: 'h', label: 'Hobgoblin' }]);
    expect(flat(t.el.querySelector('app-cast-targets'))).toContain('Hobgoblin');
  });

  it('cannot pick a target that is gone', async () => {
    const t = await open();
    const [goblin] = list().targets;
    await t.replace([{ ...goblin, combatantId: 'h', label: 'Hobgoblin' }]);
    expect(flat(t.el.querySelector('app-cast-targets'))).not.toContain('Goblin ');
    expect(t.radio().checked).toBe(false);
  });

  it('stays as it was while the roll it sent is held for a question', async () => {
    const t = await open();
    t.castSpell.mockRejectedValueOnce(
      new HeldRollAsked(heldLucky([1], 6, { holdId: 'h1' }), encounter({ combatants: [] })),
    );
    await t.sheet.caller.cast({ face: 1 });
    await t.set({ distanceFt: 60 });
    expect(t.castSpell).toHaveBeenCalledTimes(1);
    expect(t.sheet.ch.far().targets[0].distanceFt).toBe(30);
  });

  it('sends the same roll again while the options are read after its answer was lost', async () => {
    const t = await open();
    t.castSpell.mockRejectedValueOnce(new ConnectError('down', Code.Unavailable));
    await t.sheet.caller.cast({ face: 12 });
    await t.read();
    expect(flat(t.el.querySelector('#cast-reading'))).toBe('');
    expect(t.el.querySelector('.frame__sub')!.classList).not.toContain('frame__sub--under');
  });

  it('keeps its subtitle while the roll it sent is held for a question', async () => {
    const t = await open();
    t.castSpell.mockRejectedValueOnce(
      new HeldRollAsked(heldLucky([1], 6, { holdId: 'h1' }), encounter({ combatants: [] })),
    );
    await t.sheet.caller.cast({ face: 1 });
    await t.read();
    expect(flat(t.el.querySelector('#cast-reading'))).toBe('');
    expect(t.el.querySelector('.frame__sub')!.classList).not.toContain('frame__sub--under');
  });

  it('sends another mode after a lost answer, still following nothing', async () => {
    const t = await open();
    t.castSpell.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    await t.sheet.caller.cast({ face: 12 });
    [...t.el.querySelectorAll<HTMLElement>('.radio')]
      .find((r) => r.textContent!.includes('Desvantagem'))!
      .querySelector('input')!
      .click();
    await t.set({});
    const reason = t.el.querySelector<HTMLInputElement>('.reason__field')!;
    reason.value = 'está escuro';
    reason.dispatchEvent(new Event('input'));
    // The list changes under the new pick: the sheet still shows it as it was sent.
    await t.set({ distanceFt: 60 });
    expect(t.sheet.ch.far().targets[0].distanceFt).toBe(30);
    await t.sheet.caller.cast({ face: 12 });
    const [first, other] = t.castSpell.mock.calls as unknown[][];
    expect(other[10]).toMatchObject({ mode: RollMode.DISADVANTAGE });
    expect(other[7]).not.toBe(first[7]);
  });

  it('has another key for another face after a lost answer, and the same one for the same face', async () => {
    const t = await open();
    t.castSpell.mockRejectedValue(new ConnectError('down', Code.Unavailable));
    await t.sheet.caller.cast({ face: 12 });
    await t.sheet.caller.cast({ face: 12 });
    await t.sheet.caller.cast({ face: 13 });
    const keys = t.castSpell.mock.calls.map((c) => (c as unknown[])[7]);
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[1]);
  });
});
