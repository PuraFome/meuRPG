// The concentration question (#2060): the save's modifier and what adds to it, by name, and every die asked at once.
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { Code, ConnectError } from '@connectrpc/connect';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { CombatantKind, ReactionKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  EffectModifierKind,
  EffectRollKind,
  type LastingEffect,
} from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter, reactionWindow } from '../../../../core/combat/combat-testing';
import { lastingEffect } from '../../../../core/effects/effects-testing';
import { ResourceClient } from '../../../../core/resources/resources-client';
import { RollAnimator } from '../../../../shared/roll-overlay/roll-animator';
import { settle } from '../../../../../test-settle';
import { ReactionSheet, type ReactionSheetData } from './reaction-sheet';

const plain = (text: string | null | undefined) => (text ?? '').replace(/\s+/g, ' ').trim();

const bless = lastingEffect({
  id: 'bless',
  modifiers: [
    {
      kind: EffectModifierKind.ROLL_DIE,
      die: 4,
      sign: 1,
      appliesTo: [EffectRollKind.ATTACK, EffectRollKind.SAVE],
    },
  ],
});
const mark = lastingEffect({
  id: 'mark',
  sourceNamePt: 'Marca de Nanquim',
  modifiers: [{ kind: EffectModifierKind.ROLL_BONUS, value: 3, appliesTo: [EffectRollKind.SAVE] }],
});
// A penalty of one ability's saves: the wire does not carry which, so the app cannot say it adds to this one.
const slow = lastingEffect({
  id: 'slow',
  sourceNamePt: 'Lentidão',
  modifiers: [{ kind: EffectModifierKind.ROLL_BONUS, value: -2, appliesTo: [EffectRollKind.SAVE] }],
});
const bane = lastingEffect({
  id: 'bane',
  sourceNamePt: 'Perdição',
  modifiers: [
    { kind: EffectModifierKind.ROLL_DIE, die: 4, sign: -1, appliesTo: [EffectRollKind.SAVE] },
  ],
});

describe('ReactionSheet: the concentration question', () => {
  const api = {
    answerReaction: vi.fn(),
    resolveConcentrationSave: vi.fn(),
    markReactionRolling: vi.fn(),
    get: vi.fn(),
  };

  function setup(prompt: object = {}, effects: LastingEffect[] = [bless, mark, slow]) {
    const window = reactionWindow({
      id: 'w1',
      kind: ReactionKind.CONCENTRATION_SAVE,
      reactorId: 'me',
      reactorLabel: 'Brisa',
      reactorIsPlayer: true,
      prompt: {
        case: 'concentrationSave',
        value: {
          spellNamePt: 'Voo',
          damageTaken: 8,
          dc: 10,
          saveBonus: 5,
          bonusKnown: true,
          mode: 'normal',
          modeSourcesPt: [],
          ...prompt,
        },
      } as never,
    } as never);
    const state = new CombatState();
    state.apply(
      encounter({
        reactionWindows: [window],
        combatants: [combatant({ id: 'me', label: 'Brisa', kind: CombatantKind.PLAYER, effects })],
      } as never),
    );
    state.noteReactionOpened(window.id);
    const data: ReactionSheetData = {
      campaignId: 'camp',
      encounterId: 'enc',
      window,
      round: 2,
      usage: [],
      pact: null,
      state,
      armorClass: 15,
      diceMode: DiceMode.PHYSICAL,
      preference: DicePreference.PHYSICAL,
    };
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close: vi.fn(), disableClose: true } },
        { provide: CombatClient, useValue: fakeCombatClient(api) },
        { provide: ResourceClient, useValue: { answerHeldRoll: vi.fn() } },
        { provide: RollAnimator, useValue: { play: vi.fn() } },
      ],
    });
    const fixture = TestBed.createComponent(ReactionSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const button = (label: string) =>
      Array.from(el.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        plain(b.textContent).includes(label),
      )!;
    const labels = () => Array.from(el.querySelectorAll('label'), (l) => plain(l.textContent));
    const type = () => {
      button('Digitar o resultado').click();
      fixture.detectChanges();
    };
    const confirm = async (...faces: string[]) => {
      const fields = el.querySelectorAll<HTMLInputElement>('input[type="text"]');
      faces.forEach((face, i) => {
        fields[i].value = face;
        fields[i].dispatchEvent(new Event('input'));
      });
      fixture.detectChanges();
      button('Confirmar').click();
      await settle(fixture);
    };
    const write = (at: number, face: string) => {
      const field = el.querySelectorAll<HTMLInputElement>('input[type="text"]')[at];
      field.value = face;
      field.dispatchEvent(new Event('input'));
      fixture.detectChanges();
    };
    const values = () =>
      Array.from(el.querySelectorAll<HTMLInputElement>('input[type="text"]'), (i) => i.value);
    const total = () => plain(el.querySelector('.type__num')?.textContent);
    // The combat read again while the sheet is open.
    let revision = 1;
    const read = async (next: LastingEffect[], value: object = {}) => {
      const now = { ...window.prompt.value, ...value };
      state.apply(
        encounter({
          revision: ++revision,
          reactionWindows: [{ ...window, prompt: { case: 'concentrationSave', value: now } }],
          combatants: [
            combatant({ id: 'me', label: 'Brisa', kind: CombatantKind.PLAYER, effects: next }),
          ],
        } as never),
      );
      await settle(fixture);
    };
    return {
      el,
      type,
      confirm,
      labels,
      write,
      values,
      total,
      read,
      text: () => plain(el.textContent),
    };
  }

  beforeEach(() => {
    for (const fn of Object.values(api)) {
      fn.mockReset();
    }
    api.resolveConcentrationSave.mockResolvedValue({
      encounter: encounter({} as never),
      result: undefined,
    });
  });

  it('says the modifier and the flat bonus by name, and asks for the d20 and the d4 at once', async () => {
    const s = setup();
    expect(s.text()).toContain('Seu modificador: +5.');
    expect(s.text()).toContain('Inclui Marca de Nanquim +3.');
    expect(s.text()).not.toContain('Lentidão');
    s.type();
    expect(s.labels()).toEqual([
      'Resultado do d4 (Bênção)',
      'Role 1d20 para o teste de resistência de Constituição',
    ]);
    await s.confirm('3', '12');
    expect(api.resolveConcentrationSave).toHaveBeenCalledTimes(1);
    expect(api.resolveConcentrationSave.mock.calls[0][3]).toMatchObject({
      kind: 'typed',
      face: 12,
      extra: [3],
    });
  });

  for (const mode of ['advantage', 'disadvantage']) {
    it(`asks for two d20 and the d4 with ${mode}`, () => {
      const s = setup({ mode });
      s.type();
      expect(s.labels()).toEqual(['Resultado do d4 (Bênção)', 'Primeiro d20', 'Segundo d20']);
    });
  }

  it('learns of an effect it cannot read from the refusal, and names it "Outra fonte"', async () => {
    api.resolveConcentrationSave.mockRejectedValueOnce(
      new ConnectError('the roll takes 1 more die(s)', Code.InvalidArgument),
    );
    const s = setup({}, []);
    s.type();
    expect(s.labels()).toHaveLength(1);
    await s.confirm('12');
    expect(s.labels()[0]).toBe('Resultado do d4 (Outra fonte)');
  });

  it('says no modifier when the app does not know it', () => {
    const s = setup({ bonusKnown: false, saveBonus: 0 }, []);
    expect(s.text()).not.toContain('Seu modificador');
    expect(s.text()).not.toContain('Inclui');
  });

  for (const [name, effect, total] of [
    ['adds Bênção', bless, '20'],
    ['takes Perdição', bane, '14'],
  ] as const) {
    it(`${name} to the live total, which waits for every die`, () => {
      const s = setup({}, [effect]);
      s.type();
      s.write(1, '12');
      expect(s.total()).toBe('');
      expect(s.text()).not.toContain('Confirmar 12');
      s.write(0, '3');
      expect(s.total()).toBe(total);
    });
  }

  it('counts the d4 with the d20 that counts when two are rolled', () => {
    const s = setup({ mode: 'advantage' }, [bless]);
    s.type();
    s.write(1, '12');
    s.write(2, '4');
    expect(s.total()).toBe('');
    s.write(0, '3');
    expect(s.total()).toBe('20');
  });

  it('takes away the field of an effect that ends, and sends what is left', async () => {
    const s = setup({}, [bless]);
    s.type();
    s.write(1, '12');
    await s.read([]);
    expect(s.labels()).toHaveLength(1);
    expect(s.values()).toEqual(['12']);
    await s.confirm('12');
    expect(api.resolveConcentrationSave.mock.calls[0][3]).toEqual({ kind: 'typed', face: 12 });
  });

  it('adds the field of an effect that comes, keeping what was typed, with the modifier of that moment', async () => {
    const s = setup({}, [bless]);
    s.type();
    s.write(0, '3');
    s.write(1, '12');
    await s.read([bless, bane, mark], { saveBonus: 8 });
    expect(s.values()).toEqual(['3', '', '12']);
    expect(s.text()).toContain('Seu modificador: +8. Inclui Marca de Nanquim +3.');
    s.write(1, '1');
    expect(s.total()).toBe('22');
  });

  it('keeps the dice a refusal asked for when the effects change', async () => {
    api.resolveConcentrationSave.mockRejectedValueOnce(
      new ConnectError('the roll takes 2 more die(s)', Code.InvalidArgument),
    );
    const s = setup({}, [bless]);
    s.type();
    await s.confirm('3', '12');
    await s.read([bane]);
    expect(s.labels().slice(0, 2)).toEqual([
      'Resultado do d4 (Outra fonte)',
      'Resultado do d4 (Outra fonte)',
    ]);
  });

  it('asks and names nothing of an aura the saver bears for its enemies', () => {
    const aura = lastingEffect({
      id: 'aura',
      sourceNamePt: 'Aura de Sombra',
      affects: 'enemies',
      modifiers: [...bless.modifiers, ...mark.modifiers],
    });
    const s = setup({}, [aura]);
    expect(s.text()).not.toContain('Inclui');
    s.type();
    expect(s.labels()).toHaveLength(1);
  });
});
