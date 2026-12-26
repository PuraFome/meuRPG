// The damage of a spell attack on the marked target carries the part of the caster's effect beside the spell's own:
// each field names its part, and what is typed goes back under the key the server reads.
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import { PendingDamageStatus } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { ActionEconomy } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { SpellCatalog } from '../../../../core/combat/spell-catalog';
import { CastSheet, type CastSheetData } from './cast-sheet';

const part = (over: Record<string, unknown>) => ({
  flat: 0,
  slotOptions: [],
  ...over,
});

/** The sheet at one damage still to roll, with the spell's own part and the part of the effect. */
async function open(effectType: { key: string; pt: string }, preference: DicePreference) {
  TestBed.resetTestingModule();
  const rollDamage = vi.fn().mockRejectedValue(new Error('lost'));
  const data = {
    campaignId: 'c',
    encounterId: 'enc',
    casterId: 's',
    round: 1,
    spellKey: 'spell:inflict-wounds',
    name: 'Infligir Ferimentos',
    level: 1,
    concentration: false,
    cantripDice: '',
    economy: ActionEconomy.ACTION,
    slots: [],
    usage: [],
    pact: null,
    targets: undefined,
    shieldFree: null,
    shieldName: '',
    attackBonus: 0,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference,
    state: {
      encounter: signal(encounter({ combatants: [combatant({ id: 't', label: 'Goblin' })] })),
      apply: vi.fn(),
    },
    resume: [
      {
        id: 'p1',
        targetId: 't',
        status: PendingDamageStatus.AWAITING_ROLL,
        diceCount: 3,
        diceSides: 10,
        bonus: 0,
        criticalMax: 0,
        parts: [
          part({
            key: 'weapon',
            labelPt: 'Infligir Ferimentos',
            diceCount: 3,
            diceSides: 10,
            damageTypeKey: 'damage-type:necrotic',
            damageTypePt: 'necrótico',
          }),
          part({
            key: 'spell:sinal-da-presa',
            labelPt: 'Sinal da Presa',
            diceCount: 1,
            diceSides: 6,
            auto: true,
            available: true,
            damageTypeKey: effectType.key,
            damageTypePt: effectType.pt,
          }),
        ],
      },
    ],
  } as unknown as CastSheetData;
  TestBed.configureTestingModule({
    providers: [
      { provide: CombatClient, useValue: fakeCombatClient({ rollDamage }) },
      { provide: SpellCatalog, useValue: { details: () => Promise.resolve(null) } },
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: vi.fn() } },
    ],
  });
  const fixture = TestBed.createComponent(CastSheet);
  const settle = async () => {
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  await settle();
  const el = fixture.nativeElement as HTMLElement;
  const step = () => el.querySelector('app-cast-damage-roll')!;
  return { rollDamage, settle, step, fixture };
}

async function type(
  { settle, step, fixture }: Awaited<ReturnType<typeof open>>,
  sums: readonly string[],
) {
  (fixture.componentInstance as unknown as { typing: { set(v: boolean): void } }).typing.set(true);
  await settle();
  const fields = step().querySelectorAll<HTMLInputElement>('app-multi-roll input');
  expect(fields).toHaveLength(sums.length);
  fields.forEach((f, i) => {
    f.value = sums[i];
    f.dispatchEvent(new Event('input'));
  });
  await settle();
  step().querySelector('form')!.dispatchEvent(new Event('submit'));
  await settle();
}

const sent = (die: unknown, choice?: unknown) => [
  'c',
  'enc',
  'p1',
  die,
  expect.any(String),
  ...(choice ? [choice] : []),
];

describe("the damage of a spell attack with the part of the caster's effect", () => {
  it('names each part and sends each sum under its damage type', async () => {
    const sheet = await open(
      { key: 'damage-type:radiant', pt: 'radiante' },
      DicePreference.PHYSICAL,
    );
    await type(sheet, ['17', '4']);
    const labels = [...sheet.step().querySelectorAll('.type__label')].map((l) =>
      l.textContent!.trim(),
    );
    expect(labels).toEqual([
      'Infligir Ferimentos, necrótico: 3d10',
      'Sinal da Presa, radiante: 1d6',
    ]);
    expect(sheet.rollDamage.mock.calls[0]).toEqual(
      sent(
        { parts: true },
        {
          typedParts: [
            { damageType: 'damage-type:necrotic', sum: 17 },
            { damageType: 'damage-type:radiant', sum: 4 },
          ],
        },
      ),
    );
  });

  it('asks one sum for both when the effect takes the type of the spell', async () => {
    const sheet = await open(
      { key: 'damage-type:necrotic', pt: 'necrótico' },
      DicePreference.PHYSICAL,
    );
    await type(sheet, ['21']);
    expect(sheet.step().querySelector('.type__label')!.textContent!.trim()).toBe(
      'Soma dos dados: 3d10 + 1d6',
    );
    expect(sheet.rollDamage.mock.calls[0]).toEqual(
      sent({ parts: true }, { typedParts: [{ damageType: 'damage-type:necrotic', sum: 21 }] }),
    );
  });

  it('rolls every part in the app with one request', async () => {
    const sheet = await open({ key: 'damage-type:radiant', pt: 'radiante' }, DicePreference.APP);
    const button = [...sheet.step().querySelectorAll('button')].find((b) =>
      b.textContent!.includes('no app'),
    )!;
    button.click();
    await sheet.settle();
    expect(sheet.rollDamage.mock.calls[0]).toEqual(sent({ inApp: true }));
  });
});
