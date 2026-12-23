// A spell that is several attack rolls, with physical dice: one typed d20 (or pair) for each ray (#947, RN-18).
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { CoverDegree, CoverSource } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { ActionEconomy, SpellAttackType } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { CastSheet, type CastSheetData } from './cast-sheet';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

function tgt(id: string, label: string, rollMode: RollMode = RollMode.NORMAL) {
  return {
    combatantId: id,
    label,
    state: 1,
    cover: CoverDegree.NONE,
    coverSource: CoverSource.UNSPECIFIED,
    tooFar: false,
    untargetable: false,
    distanceFt: 30,
    rollMode,
    sources: [],
    criticalOnHit: false,
  };
}

interface Opts {
  diceMode?: DiceMode;
  targets?: ReturnType<typeof tgt>[];
  /** A spell of several targets with one attack roll each, not Raio Ardente's rays. */
  multi?: boolean;
}

async function open(opts: Opts = {}) {
  TestBed.resetTestingModule();
  const castSpell = vi.fn().mockRejectedValue(new Error('recusado'));
  const key = opts.multi ? 'spell:two-bolts' : 'spell:scorching-ray';
  const targets = opts.targets ?? [tgt('a', 'Goblin'), tgt('b', 'Esqueleto')];
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 'm',
    round: 1,
    spellKey: key,
    name: opts.multi ? 'Raio Duplo' : 'Raio Ardente',
    level: 2,
    concentration: false,
    cantripDice: '',
    economy: ActionEconomy.ACTION,
    slots: [{ level: 2, pact: false, free: 2 }],
    usage: [{ level: 2, total: 2, used: 0 }],
    pact: null,
    targets: {
      spellKey: key,
      targets,
      maxTargets: opts.multi ? 2 : 0,
      extraTargetPerLevel: false,
      darts: opts.multi ? [] : [{ slotLevel: 2, darts: 3 }],
    },
    shieldFree: null,
    shieldName: 'Escudo Arcano',
    attackBonus: 7,
    diceMode: opts.diceMode ?? DiceMode.PHYSICAL,
    preference: DicePreference.APP,
    state: {
      encounter: signal(
        encounter({ combatants: [combatant({ id: 'm', label: 'Mago' })] } as never),
      ),
      apply: vi.fn(),
    },
  } as unknown as CastSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({ castSpell }) },
      {
        provide: SpellCatalog,
        useValue: {
          details: () =>
            Promise.resolve({
              spell: { level: 2 },
              attackType: SpellAttackType.RANGED,
              healBySlotLevel: {},
              damage: [],
              higherLevel: [],
            }),
        },
      },
    ],
  });
  const fixture = TestBed.createComponent(CastSheet);
  const el = fixture.nativeElement as HTMLElement;
  const settle = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  await settle();
  const buttons = () => [...el.querySelectorAll<HTMLButtonElement>('button')];
  const button = (name: string) =>
    buttons().find((b) => plain(b.textContent) === name || b.getAttribute('aria-label') === name);
  const press = async (name: string) => {
    button(name)!.click();
    await settle();
  };
  /** "Pôr um raio em X", `n` times. */
  const give = async (label: string, n: number) => {
    for (let i = 0; i < n; i++) {
      await press(`Pôr um raio em ${label}`);
    }
  };
  const take = (label: string) => press(`Tirar um raio de ${label}`);
  const pick = async (label: string) => {
    [...el.querySelectorAll<HTMLElement>('app-cast-targets label')]
      .find((l) => l.textContent!.includes(label))!
      .querySelector('input')!
      .click();
    await settle();
  };
  const mode = async (word: string) => {
    [...el.querySelectorAll<HTMLElement>('.radio')]
      .find((r) => r.textContent!.includes(word))!
      .querySelector('input')!
      .click();
    await settle();
  };
  const rows = () => [
    ...el.querySelectorAll<HTMLElement>('ul[aria-label="O d20 de cada raio"] li'),
  ];
  const fields = () => rows().flatMap((r) => [...r.querySelectorAll<HTMLInputElement>('input')]);
  const type = async (field: HTMLInputElement, value: string) => {
    field.value = value;
    field.dispatchEvent(new Event('input'));
    await settle();
  };
  const fillAll = async (values: readonly string[]) => {
    for (const [i, v] of values.entries()) {
      await type(fields()[i], v);
    }
  };
  const text = () => plain(el.textContent);
  const confirm = () => buttons().find((b) => plain(b.textContent).startsWith('Confirmar os'));
  return {
    fixture,
    el,
    castSpell,
    button,
    press,
    give,
    take,
    pick,
    mode,
    rows,
    fields,
    type,
    fillAll,
    text,
    confirm,
    settle,
  };
}

describe('CastSheet: a typed d20 for each ray', () => {
  it('asks one d20 for each ray, in the order of the targets and of their rays', async () => {
    const s = await open();
    await s.give('Goblin', 2);
    await s.give('Esqueleto', 1);
    expect(s.text()).toContain('Role 3d20 para Raio Ardente (+7)');
    expect(s.text()).toContain('Um d20 para cada raio, na ordem dos raios (1 a 20 cada).');
    expect(s.rows().map((r) => plain(r.querySelector('.ray__n')?.textContent))).toEqual([
      'Raio 1 · Goblin',
      'Raio 2 · Goblin',
      'Raio 3 · Esqueleto',
    ]);
    expect(plain(s.rows()[0].textContent)).toContain('1 a 20');
    expect(s.confirm()!.getAttribute('aria-disabled')).toBe('true');
    expect(s.text()).toContain('Faltam o d20 do raio 1, o do raio 2 e o do raio 3.');

    await s.fillAll(['15', '24']);
    expect(plain(s.rows()[0].textContent)).toContain('15 + 7 = 22');
    expect(plain(s.rows()[1].textContent)).toContain('Digite um número de 1 a 20');
    expect(s.text()).toContain('Faltam o d20 do raio 2 e o do raio 3.');
    await s.fillAll(['15', '4']);
    expect(s.text()).toContain('Falta o d20 do raio 3.');
    await s.fillAll(['15', '4', '18']);
    expect(plain(s.confirm()!.textContent)).toBe('Confirmar os 3 raios');
    s.confirm()!.click();
    await s.settle();
    const args = s.castSpell.mock.calls[0];
    expect(args[5]).toEqual([
      { combatantId: 'a', darts: 2 },
      { combatantId: 'b', darts: 1 },
    ]);
    expect(args[6]).toEqual({ rays: [[15], [4], [18]] });
  });

  it('waits with the sheet’s sentence while not every ray has a target, showing the given ones', async () => {
    const s = await open();
    await s.give('Goblin', 2);
    expect(s.rows()).toHaveLength(2);
    await s.fillAll(['10', '11']);
    expect(s.confirm()!.getAttribute('aria-disabled')).toBe('true');
    expect(s.text()).toContain('Distribua todos os raios: 2 de 3.');
    s.confirm()!.click();
    expect(s.castSpell).not.toHaveBeenCalled();
  });

  it('empties only the field of the ray moved to another target', async () => {
    const s = await open();
    await s.give('Goblin', 2);
    await s.give('Esqueleto', 1);
    await s.fillAll(['15', '4', '18']);
    await s.take('Goblin');
    await s.give('Esqueleto', 1);
    expect(s.rows().map((r) => plain(r.querySelector('.ray__n')?.textContent))).toEqual([
      'Raio 1 · Goblin',
      'Raio 2 · Esqueleto',
      'Raio 3 · Esqueleto',
    ]);
    expect(s.fields().map((f) => f.value)).toEqual(['15', '18', '']);
  });

  it('asks two d20 a ray with advantage, saying which counts, and empties them on a new mode', async () => {
    const s = await open({
      targets: [tgt('a', 'Goblin', RollMode.ADVANTAGE)],
    });
    await s.give('Goblin', 3);
    expect(s.fields()).toHaveLength(6);
    expect(s.text()).toContain('Role 6d20 para Raio Ardente (+7)');
    await s.fillAll(['9', '15', '3', '4', '5', '6']);
    expect(plain(s.rows()[0].textContent)).toContain('Conta o maior: 15 + 7 = 22');
    await s.mode('Normal');
    const reason = s.el.querySelector<HTMLInputElement>('.reason__field')!;
    await s.type(reason, 'fumaça');
    expect(s.fields().map((f) => f.value)).toEqual(['', '', '']);
  });

  it('keeps what was typed after a refusal, and the retry key stays until the faces change', async () => {
    const s = await open();
    await s.give('Goblin', 3);
    await s.fillAll(['15', '4', '18']);
    /** Confirms and waits for the refused answer to be on screen, so the next tap is not dropped as busy. */
    const send = async () => {
      s.confirm()!.click();
      await vi.waitFor(() => {
        s.fixture.detectChanges();
        expect(s.confirm()!.getAttribute('aria-disabled')).not.toBe('true');
        expect(s.el.querySelector('[role="alert"]')).not.toBeNull();
      });
    };
    await send();
    expect(s.fields().map((f) => f.value)).toEqual(['15', '4', '18']);
    await send();
    await s.type(s.fields()[2], '19');
    await send();
    const keys = s.castSpell.mock.calls.map((c) => c[7]);
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
  });

  it('offers the two buttons first where the player chooses, and typing opens the rows', async () => {
    const s = await open({ diceMode: DiceMode.PLAYERS_CHOOSE });
    await s.give('Goblin', 3);
    expect(s.text()).toContain('Conjurar e rolar no app');
    expect(s.rows()).toHaveLength(0);
    await s.press('Digitar o resultado');
    expect(s.rows()).toHaveLength(3);
  });

  it('asks a d20 for each target of a spell that attacks several', async () => {
    const s = await open({ multi: true });
    await s.pick('Goblin');
    await s.pick('Esqueleto');
    await s.fillAll(['12', '8']);
    s.confirm()!.click();
    await s.settle();
    expect(s.castSpell.mock.calls[0][6]).toEqual({ rays: [[12], [8]] });
  });

  it('holds typed rays back while targets suggest different modes and none is picked', async () => {
    const s = await open({
      targets: [tgt('a', 'Goblin'), tgt('b', 'Esqueleto', RollMode.DISADVANTAGE)],
    });
    await s.give('Goblin', 2);
    await s.give('Esqueleto', 1);
    await s.fillAll(['12', '8', '3']);
    expect(s.confirm()!.getAttribute('aria-disabled')).toBe('true');
    expect(s.text()).toContain('Com dados físicos, escolha um alvo por vez.');
  });
});
