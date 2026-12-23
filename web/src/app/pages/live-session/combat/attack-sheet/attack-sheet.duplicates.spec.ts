import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackOutcome,
  AttackRollSchema,
  CombatantKind,
  CombatantSide,
  DiceRollSchema,
  EncounterBlockedReason,
  EncounterBlockedSchema,
  EncounterMode,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { DuplicateRollSchema, RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();
const sword = {
  key: 'attack:longsword',
  name: 'Longsword',
  namePt: 'Espada longa',
  attackBonus: 6,
  saveDc: 0,
  rangeFt: 5,
  longRangeFt: 0,
  damage: '1d8 + 3',
  damageTypePt: 'cortante',
  kind: 0,
} as unknown as Attack;
const toren = combatant({
  id: 't',
  label: 'Toren',
  kind: CombatantKind.PLAYER,
  side: CombatantSide.PARTY,
  mine: true,
});
const mage = combatant({ id: 'm', label: 'Arquimago' });
const target = (over: object = {}) =>
  create(TargetInReachSchema, {
    combatantId: 'm',
    label: 'Arquimago',
    distanceFt: 5,
    duplicates: 2,
    duplicateFrom: 8,
    ...over,
  });

const refusal = () =>
  new ConnectError('roll the d20 of the duplicates', Code.FailedPrecondition, undefined, [
    {
      desc: EncounterBlockedSchema,
      value: { reason: EncounterBlockedReason.DUPLICATE_ROLL_NEEDED },
    },
  ]);

const answer = (duplicateRoll?: object, outcome = AttackOutcome.MISS) => ({
  encounter: encounter({ combatants: [toren, mage], currentCombatantId: 't' }),
  roll: create(AttackRollSchema, {
    attackerId: 't',
    targetId: 'm',
    attackKey: sword.key,
    outcome,
    d20: create(DiceRollSchema, {
      diceSides: 20,
      diceCount: 1,
      faces: [14],
      modifier: 6,
      total: 20,
      physical: true,
    }),
    duplicateRoll: duplicateRoll ? create(DuplicateRollSchema, duplicateRoll) : undefined,
  }),
  pending: undefined,
});

// jsdom has no scrolling: the sheet scrolls its body to the top when an error shows.
Element.prototype.scrollTo ??= () => undefined;

function setup(
  opts: {
    diceMode?: DiceMode;
    target?: object;
    result?: unknown;
    api?: object;
    opportunity?: boolean;
  } = {},
) {
  const state = new CombatState();
  state.apply(
    encounter({
      mode: EncounterMode.THEATRE,
      currentCombatantId: 't',
      combatants: [toren, mage],
    }),
  );
  const rollAttack = vi.fn().mockResolvedValue(opts.result ?? answer());
  const data: AttackSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 't',
    round: 1,
    attack: sword,
    targets: [target(opts.target)],
    diceMode: opts.diceMode ?? DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state,
    ...(opts.opportunity
      ? { opportunity: { targetId: 'm', targetLabel: 'Arquimago', offerId: 'o', byMaster: false } }
      : {}),
  };
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({ rollAttack, ...opts.api }) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const button = (text: string) =>
    [...el.querySelectorAll('button')].find((b) => plain(b.textContent).includes(text));
  const s = {
    fixture,
    el,
    rollAttack,
    button,
    async settle() {
      await fixture.whenStable();
      fixture.detectChanges();
    },
    choose() {
      if (!opts.opportunity) {
        el.querySelector<HTMLInputElement>('input[name="attack-target"]')!.click();
        el.querySelector<HTMLInputElement>('input[name="attack-target"]')!.dispatchEvent(
          new KeyboardEvent('keydown', { key: 'Enter' }),
        );
      }
      fixture.detectChanges();
    },
    type(selector: string, value: string) {
      const field = el.querySelector<HTMLInputElement>(selector)!;
      field.value = value;
      field.dispatchEvent(new Event('input'));
      fixture.detectChanges();
    },
  };
  return s;
}

const notice =
  'Arquimago tem 2 reflexos. O d20 dos reflexos vem antes do ataque: com 8 ou mais, o ataque vai num reflexo.';
const dup = '[data-duplicate] input';
const attack = 'app-roll-picker input';

describe('AttackSheet: a target with duplicates (Reflexos)', () => {
  it('shows the count on the row and on the chosen target', () => {
    const s = setup();
    expect(plain(s.el.querySelector('.target')!.textContent)).toContain('2 reflexos');
    s.choose();
    expect(plain(s.el.querySelector('.chosen')!.textContent)).toContain('2 reflexos');
  });

  it("warns above the app's roll, which points to the notice, and sends no face", async () => {
    const s = setup();
    s.choose();
    const note = s.el.querySelector('[role="note"]')!;
    expect(plain(note.querySelector('p')!.textContent)).toBe(notice);
    expect(s.button('Rolar no app')!.getAttribute('aria-describedby')).toBe(note.id);
    expect(s.el.querySelector(dup)).toBeNull();
    s.button('Rolar no app')!.click();
    await s.settle();
    expect(s.rollAttack.mock.calls[0][11].duplicateD20Face).toBeUndefined();
  });

  it('asks for the die before the attack, waits for it and sends both', async () => {
    const s = setup({ diceMode: DiceMode.PHYSICAL });
    s.choose();
    const field = s.el.querySelector(dup)!;
    expect(plain(s.el.querySelector('[data-duplicate]')!.textContent)).toContain(
      'd20 dos reflexos Role este d20 antes do d20 do ataque. De 1 a 20.',
    );
    expect(field.getAttribute('aria-describedby')).toContain(
      s.el.querySelector('[role="note"]')!.id,
    );
    s.type(attack, '14');
    expect(s.button('Confirmar')!.textContent!.trim()).toBe('Confirmar');
    s.button('Confirmar')!.click();
    await s.settle();
    expect(s.rollAttack).not.toHaveBeenCalled();
    s.type(dup, '9');
    s.button('Confirmar 14')!.click();
    await s.settle();
    expect(s.rollAttack.mock.calls[0][5]).toEqual({ face: 14 });
    expect(s.rollAttack.mock.calls[0][11].duplicateD20Face).toBe(9);
  });

  it('says "dos d20" above the two d20 of advantage', () => {
    const s = setup({ diceMode: DiceMode.PHYSICAL, target: { rollMode: RollMode.ADVANTAGE } });
    s.choose();
    expect(plain(s.el.querySelector('[data-duplicate]')!.textContent)).toContain(
      'Role este d20 antes dos d20 do ataque.',
    );
  });

  it('takes "Digitar o resultado" to the die of the duplicates', async () => {
    const s = setup();
    s.choose();
    s.button('Digitar o resultado')!.click();
    await s.settle();
    expect(document.activeElement).toBe(s.el.querySelector(dup));
  });

  describe('a refusal on a screen older than the combat', () => {
    const run = async (row: object | null) => {
      const turnOptions = vi.fn().mockResolvedValue({
        attackTargets: row ? [{ attackKey: sword.key, targets: [target(row)] }] : [],
      });
      const s = setup({
        diceMode: DiceMode.PHYSICAL,
        target: { duplicates: 0, duplicateFrom: 0 },
        api: { turnOptions, rollAttack: vi.fn().mockRejectedValue(refusal()) },
      });
      s.choose();
      expect(s.el.querySelector(dup)).toBeNull();
      s.type(attack, '14');
      s.button('Confirmar')!.click();
      await s.settle();
      await s.settle();
      return s;
    };

    it('says why, shows the notice and the field with the focus, and keeps the number typed', async () => {
      const s = await run({});
      expect(plain(s.el.querySelector('[role="alert"]')!.textContent)).toContain(
        'O alvo tem reflexos: digite também o d20 dos reflexos. Nada foi gasto.',
      );
      expect(plain(s.el.querySelector('[role="note"] p')!.textContent)).toBe(notice);
      expect(document.activeElement).toBe(s.el.querySelector(dup));
      expect(s.el.querySelector<HTMLInputElement>(attack)!.value).toBe('14');
    });

    it('shows the field alone while the count is not known', async () => {
      const s = await run(null);
      expect(s.el.querySelector(dup)).not.toBeNull();
      expect(s.el.querySelector('[role="note"]')).toBeNull();
    });
  });

  describe('the result', () => {
    const rolled = async (duplicateRoll: object | undefined, outcome = AttackOutcome.MISS) => {
      const s = setup({ result: answer(duplicateRoll, outcome) });
      s.choose();
      s.button('Rolar no app')!.click();
      await s.settle();
      return { s, text: plain(s.el.querySelector('.result')!.textContent) };
    };

    it('says a duplicate was hit, with the neutral pill and no damage', async () => {
      const { s, text } = await rolled({
        face: 14,
        needed: 8,
        struck: true,
        destroyed: true,
        left: 1,
      });
      expect(text).toContain('Reflexosd20 dos reflexos: 14. O ataque foi num reflexo.');
      expect(plain(s.el.querySelector('.pill')!.textContent)).toBe('groupAcertou um reflexo');
      expect(s.el.querySelector('.pill--neutral')).not.toBeNull();
      expect(text).toContain('O reflexo se desfez. Resta 1.');
      expect(text).toContain('Sem dano: o ataque foi num reflexo.');
      expect(s.el.querySelector('.dmg')).toBeNull();
    });

    it('says a duplicate was struck and missed', async () => {
      const { text } = await rolled({ face: 11, struck: true, left: 2 });
      expect(text).toContain('Nenhum reflexo se desfez. Restam 2.');
      expect(text).toContain('Errou');
    });

    it('says the attack went to the target', async () => {
      const { text } = await rolled({ face: 4, left: 2 });
      expect(text).toContain('d20 dos reflexos: 4. O ataque foi no alvo.');
      expect(text).toContain('Sem dano: o ataque errou.');
      expect(text).not.toContain('Restam');
    });

    it('says the last one ended the spell', async () => {
      const { text } = await rolled({ face: 15, struck: true, destroyed: true, left: 0 });
      expect(text).toContain('Era o último reflexo: a magia acabou.');
    });

    it('reads an ordinary miss for who may not read the effect', async () => {
      const { text } = await rolled(undefined);
      expect(text).toContain('Errou');
      expect(text).not.toContain('reflexo');
    });
  });
});
