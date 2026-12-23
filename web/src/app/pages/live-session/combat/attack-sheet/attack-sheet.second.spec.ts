import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { Code, ConnectError } from '@connectrpc/connect';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  CombatantKind,
  EncounterMode,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const cantrip = {
  key: 'spell:lamina-de-brasa@mesa@attack:dagger',
  name: 'Ember Blade with Dagger',
  namePt: 'Lâmina de Brasa com Adaga',
  attackBonus: 6,
  saveDc: 0,
  rangeFt: 5,
  longRangeFt: 0,
  damage: '1d4+3',
  damageTypePt: 'perfurante',
  castSpellKey: 'spell:lamina-de-brasa@mesa',
  kind: 0,
} as unknown as Attack;

const goblin2 = { combatantId: 'g2', label: 'Goblin 2', ally: false, player: false };
const goblin3 = { combatantId: 'g3', label: 'Goblin 3', ally: false, player: false };
const brasa = { combatantId: 'br', label: 'Brasa', ally: true, player: true };

type Init = MessageInitShape<typeof PendingDamageSchema>;

const damage = (more: Init = {}) =>
  create(PendingDamageSchema, {
    id: 'p1',
    attackerId: 't',
    targetId: 'g1',
    attackKey: cantrip.key,
    status: PendingDamageStatus.AWAITING_ROLL,
    diceCount: 2,
    diceSides: 8,
    bonus: 3,
    damageTypePt: 'perfurante',
    parts: [
      {
        key: 'weapon',
        labelPt: 'Adaga',
        diceCount: 1,
        diceSides: 4,
        flat: 3,
        damageTypeKey: 'damage-type:piercing',
        damageTypePt: 'perfurante',
      },
      {
        key: 'cantrip',
        labelPt: 'Lâmina de Brasa',
        diceCount: 1,
        diceSides: 8,
        damageTypeKey: 'damage-type:fire',
        damageTypePt: 'fogo',
      },
    ],
    secondCreatures: [goblin2],
    secondDice: { diceCount: 1, diceSides: 8, bonus: 3, damageTypePt: 'fogo' },
    secondWithinFt: 5,
    ...more,
  } as Init);

const secondRolled = (targetId: string, status = PendingDamageStatus.APPLIED) =>
  create(PendingDamageSchema, {
    id: 'p2',
    attackerId: 't',
    targetId,
    status,
    amount: 7,
    damageTypePt: 'fogo',
    roll: { diceCount: 1, diceSides: 8, faces: [4], modifier: 3, total: 7 },
  });

describe('AttackSheet: the second creature of a weapon cantrip (#868)', () => {
  const rollDamage = vi.fn();
  const turnOptions = vi.fn();
  const state = new CombatState();

  function open(pending = damage(), mode = EncounterMode.GRID, diceMode = DiceMode.APP) {
    state.apply(
      encounter({
        mode,
        currentCombatantId: 't',
        combatants: [
          combatant({ id: 't', label: 'Faísca', kind: CombatantKind.PLAYER, mine: true }),
          combatant({ id: 'g1', label: 'Goblin 1' }),
          combatant({ id: 'g2', label: 'Goblin 2' }),
        ],
      }),
    );
    const data: AttackSheetData = {
      campaignId: 'c',
      encounterId: 'enc',
      attackerId: 't',
      round: 1,
      attack: cantrip,
      diceMode,
      preference: DicePreference.APP,
      state,
      targets: [],
      resume: { pending, targetLabel: 'Goblin 1' },
    };
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: { close: () => undefined } },
        { provide: CombatClient, useValue: fakeCombatClient({ rollDamage, turnOptions }) },
      ],
    });
    const fixture = TestBed.createComponent(AttackSheet);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const settle = async () => {
      for (let i = 0; i < 4; i++) {
        await fixture.whenStable();
        fixture.detectChanges();
      }
    };
    const text = () => plain(el.textContent);
    const button = (name: string) =>
      Array.from(el.querySelectorAll('button')).find((b) => plain(b.textContent).includes(name))!;
    const cards = () =>
      Array.from(el.querySelectorAll('app-choice-cards label')).map((l) =>
        plain(
          Array.from(l.querySelectorAll('.row__title, .row__detail'), (x) => x.textContent).join(
            ' ',
          ),
        ),
      );
    const radio = (name: string) =>
      Array.from(el.querySelectorAll('app-choice-cards label'))
        .find((l) => plain(l.textContent).startsWith(name))!
        .querySelector('input')!;
    const checked = () =>
      Array.from(el.querySelectorAll<HTMLInputElement>('app-choice-cards input'))
        .filter((i) => i.checked)
        .map((i) => plain(i.closest('label')!.textContent));
    const choose = async (name: string) => {
      radio(name).click();
      await settle();
    };
    const type = async (index: number, value: string) => {
      const field = el.querySelectorAll<HTMLInputElement>('input.type__field')[index];
      field.value = value;
      field.dispatchEvent(new Event('input'));
      await settle();
    };
    const labels = () =>
      Array.from(el.querySelectorAll('.type__label')).map((l) => plain(l.textContent));
    return { el, settle, text, button, cards, checked, choose, type, labels };
  }

  const roll = 'Rolar 1d4 + 1d8 + 3 no app';

  function answers(cast = [secondRolled('g2')]) {
    rollDamage.mockResolvedValue({
      encounter: state.encounter()!,
      pending: damage({ status: PendingDamageStatus.APPLIED, amount: 12 }),
      cast,
    });
  }

  beforeEach(() => {
    Element.prototype.scrollTo = vi.fn();
    rollDamage.mockReset();
    turnOptions.mockReset();
  });

  it('names the spell in the title and the weapon under it', () => {
    const { el } = open();
    expect(plain(el.querySelector('.sheet__title')!.textContent)).toBe(
      'Atacar com Lâmina de Brasa',
    );
    expect(plain(el.querySelector('.sheet__sub')!.textContent)).toContain(
      'Faísca · com Adaga · +6 · 1d4 + 3 perfurante',
    );
  });

  it('1: asks with one enemy already chosen, and sends it with one tap', async () => {
    const { text, cards, checked, button } = open();
    expect(text()).toContain('Quem mais é atingido? Uma criatura a até 1,5 m de Goblin 1.');
    expect(cards()).toEqual(['Goblin 2 1d8 + 3 de fogo', 'Ninguém']);
    expect(checked()).toHaveLength(1);
    answers();
    button(roll).click();
    expect(JSON.stringify(rollDamage.mock.calls[0])).toContain('"targetId":"g2"');
  });

  it('2: says on a critical hit that the second dice do not double', () => {
    const { cards } = open(damage({ critical: true }));
    expect(cards()[0]).toContain('1d8 + 3 de fogo · o crítico não dobra');
  });

  it('3 and typed: one more field, the last, and the total is the target alone', async () => {
    const { text, button, type, labels, settle } = open(
      damage(),
      EncounterMode.GRID,
      DiceMode.PHYSICAL,
    );
    expect(labels().at(-1)).toBe('Lâmina de Brasa em Goblin 2: 1d8');
    expect(text()).toContain('Sem o + 3: o app soma o bônus, em Goblin 1 e em Goblin 2.');
    await type(0, '3');
    await type(1, '6');
    await type(2, '4');
    expect(button('Aplicar 12 de dano')).toBeTruthy();
    answers();
    button('Aplicar 12 de dano').click();
    await settle();
    expect(JSON.stringify(rollDamage.mock.calls[0])).toContain('"sum":4');
    expect(JSON.stringify(rollDamage.mock.calls[0])).toContain('"targetId":"g2"');
  });

  it('typed: the field goes with "Ninguém" and keeps its value between creatures', async () => {
    const { el, choose, type, labels } = open(
      damage({ secondCreatures: [goblin2, goblin3] }),
      EncounterMode.GRID,
      DiceMode.PHYSICAL,
    );
    await choose('Goblin 2');
    await type(2, '4');
    await choose('Ninguém');
    expect(labels()).toHaveLength(2);
    await choose('Goblin 3');
    expect(labels().at(-1)).toBe('Lâmina de Brasa em Goblin 3: 1d8');
    expect(el.querySelectorAll<HTMLInputElement>('input.type__field')[2].value).toBe('4');
  });

  it('4: chooses nothing with an ally near, and the roll waits, focusable, with its reason', async () => {
    const { el, cards, checked, button, choose } = open(
      damage({ secondCreatures: [goblin2, brasa] }),
    );
    expect(cards()[1]).toContain('Jogador · 1d8 + 3 de fogo');
    expect(cards().at(-1)).toContain('Ninguém');
    expect(checked()).toEqual([]);
    const b = button(roll);
    expect(b.getAttribute('aria-disabled')).toBe('true');
    expect(b.hasAttribute('disabled')).toBe(false);
    const why = el.querySelector('#' + b.getAttribute('aria-describedby'))!;
    expect(why.getAttribute('role')).toBe('status');
    expect(plain(why.textContent)).toContain('Escolha uma criatura ou “Ninguém”.');
    b.click();
    expect(rollDamage).not.toHaveBeenCalled();
    await choose('Ninguém');
    answers([]);
    button(roll).click();
    expect(rollDamage).toHaveBeenCalled();
    expect(JSON.stringify(rollDamage.mock.calls[0])).not.toContain('targetId');
  });

  it('4: an ally alone is never chosen', () => {
    expect(open(damage({ secondCreatures: [brasa] })).checked()).toEqual([]);
  });

  it('6: the result says what the second creature took', async () => {
    const { text, button, settle } = open();
    answers();
    button(roll).click();
    await settle();
    expect(text()).toContain('Também em Goblin 2: 7 de fogo · 1d8 (4) + 3');
    expect(text()).not.toContain('espera o mestre');
  });

  it('7: a player character waits for the master', async () => {
    const { text, button, choose, settle } = open(damage({ secondCreatures: [brasa] }));
    await choose('Brasa');
    answers([secondRolled('br', PendingDamageStatus.ROLLED)]);
    button(roll).click();
    await settle();
    expect(text()).toContain('Também em Brasa: 7 de fogo');
    expect(text()).not.toContain('7 de fogo · 1d8');
    expect(text()).toContain('O dano em Brasa espera o mestre.');
  });

  it('8: without a map the master judges the distance, and nothing is chosen', () => {
    const { text, checked } = open(damage({ secondWithinFt: 10 }), EncounterMode.THEATRE);
    expect(text()).toContain('Quem mais é atingido? O mestre decide quem está a 3 m de Goblin 1.');
    expect(checked()).toEqual([]);
  });

  it('9: with nobody to pick the sheet is as it was', async () => {
    const { el, text, button } = open(damage({ secondCreatures: [] }));
    expect(el.querySelector('app-choice-cards')).toBeNull();
    expect(text()).not.toContain('Quem mais é atingido?');
    expect(button(roll).getAttribute('aria-disabled')).not.toBe('true');
  });

  it('says the refusal of a creature that left the list, reads it again and chooses nothing', async () => {
    const { text, button, cards, checked, settle } = open();
    rollDamage.mockRejectedValue(new ConnectError('combatant not found', Code.NotFound));
    turnOptions.mockResolvedValue({ pendingDamages: [damage({ secondCreatures: [goblin3] })] });
    button(roll).click();
    await settle();
    expect(text()).toContain('Essa criatura não está mais na lista. Nada foi rolado.');
    expect(cards()[0]).toContain('Goblin 3');
    expect(checked()).toEqual([]);
  });
});
