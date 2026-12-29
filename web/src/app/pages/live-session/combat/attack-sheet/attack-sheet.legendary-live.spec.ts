import { create } from '@bufbuild/protobuf';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { DiceMode, DicePreference } from '../../../../../gen/meurpg/campaigns/v1/campaigns_pb';
import {
  AttackDistance,
  CombatantKind,
  CombatantSide,
  GetTurnOptionsResponseSchema,
  TargetInReachSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

// The master's legendary attack without a map: the sheet reads the creature's own options again as the fight goes on.
const { BESIDE, IN_REACH } = AttackDistance;
const flat = (n: Element | null | undefined) => n?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
const tail = {
  key: 'm#tail',
  name: 'Tail',
  namePt: 'Cauda',
  attackBonus: 14,
  rangeFt: 15,
  damage: '2d8 + 8',
  damageTypePt: 'concussão',
  melee: true,
} as unknown as Attack;
const distances = [
  { distance: BESIDE, fromFt: 0, toFt: 5 },
  { distance: IN_REACH, fromFt: 5, toFt: 15 },
];
const target = (beside: boolean) =>
  create(TargetInReachSchema, {
    combatantId: 'a',
    label: 'Ana',
    beside,
    atDistance: beside
      ? [{ distance: BESIDE }, { distance: IN_REACH }]
      : [{ distance: IN_REACH }, { distance: BESIDE }],
  });
const answer = (beside: boolean) =>
  create(GetTurnOptionsResponseSchema, {
    attackTargets: [{ attackKey: 'm#tail', targets: [target(beside)], distances }],
  });

async function open(beside: boolean) {
  // jsdom has no scrolling: the sheet scrolls to the top of each new stage.
  Element.prototype.scrollTo ??= () => undefined;
  const dragon = combatant({ id: 'd', label: 'Dragão' });
  const ana = combatant({
    id: 'a',
    label: 'Ana',
    kind: CombatantKind.PLAYER,
    side: CombatantSide.PARTY,
  });
  let revision = 1;
  const fight = () => encounter({ revision, currentCombatantId: 'a', combatants: [dragon, ana] });
  const state = new CombatState();
  state.apply(fight());
  const turnOptions = vi.fn().mockResolvedValue(answer(beside));
  const rollAttack = vi.fn().mockRejectedValue(new Error('stop'));
  const data: AttackSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 'd',
    round: 1,
    attack: tail,
    targets: [target(beside)],
    distances,
    diceMode: DiceMode.PLAYERS_CHOOSE,
    preference: DicePreference.APP,
    state,
    master: true,
    legendary: { option: 'tail', title: 'Cauda', subtitle: '', cost: 1, label: 'Dragão' },
  } as unknown as AttackSheetData;
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({ turnOptions, rollAttack }) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  el.querySelector<HTMLInputElement>('.target input')!.dispatchEvent(
    new KeyboardEvent('keydown', { key: 'Enter' }),
  );
  await settle(fixture);
  const chosen = () => flat(el.querySelector('app-distance-row [aria-checked="true"]'));
  const moveOn = async () => {
    revision++;
    state.apply(fight());
    await settle(fixture);
  };
  const sent = async () => {
    Array.from(el.querySelectorAll('button'))
      .find((b) => flat(b).includes('Rolar no app'))!
      .click();
    await settle(fixture);
    return rollAttack.mock.calls.at(-1)![11].distance as AttackDistance;
  };
  return { turnOptions, chosen, moveOn, sent, text: () => flat(el) };
}

describe("AttackSheet: the master's legendary attack follows the marks", () => {
  it('opens "Junto" for a pair marked while it is open, and sends it', async () => {
    const s = await open(false);
    expect(s.chosen()).toContain('Ao alcance');
    s.turnOptions.mockResolvedValue(answer(true));
    await s.moveOn();
    expect(s.turnOptions).toHaveBeenLastCalledWith('c', 'enc', 'd');
    expect(s.chosen()).toContain('Junto');
    expect(await s.sent()).toBe(BESIDE);
  });

  it('goes back to "Ao alcance" when the pair is unmarked while it is open', async () => {
    const s = await open(true);
    s.turnOptions.mockResolvedValue(answer(false));
    await s.moveOn();
    expect(s.chosen()).toContain('Ao alcance');
    expect(await s.sent()).toBe(IN_REACH);
  });

  it('keeps what is there when a read fails', async () => {
    const s = await open(true);
    s.turnOptions.mockRejectedValue(new Error('down'));
    await s.moveOn();
    expect(s.chosen()).toContain('Junto');
  });

  it('reads one at a time, and the last revision wins', async () => {
    const s = await open(false);
    let first!: (value: unknown) => void;
    s.turnOptions.mockClear();
    s.turnOptions.mockReturnValueOnce(new Promise((resolve) => (first = resolve)));
    s.turnOptions.mockResolvedValue(answer(true));
    await s.moveOn();
    await s.moveOn();
    await s.moveOn();
    expect(s.turnOptions).toHaveBeenCalledTimes(1);
    first(answer(false));
    await s.moveOn();
    expect(s.turnOptions.mock.calls.length).toBeGreaterThan(1);
    expect(s.chosen()).toContain('Junto');
  });

  it("goes back to the list when the target leaves the creature's options", async () => {
    const s = await open(false);
    s.turnOptions.mockResolvedValue(
      create(GetTurnOptionsResponseSchema, {
        attackTargets: [{ attackKey: 'm#tail', targets: [], distances }],
      }),
    );
    await s.moveOn();
    expect(s.text()).toContain('O alvo escolhido não pode mais ser atacado. Escolha outro.');
  });
});
