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
  CoverDegree,
  CoverSource,
  DiceRollSchema,
  HeldRollKind,
  HeldRollOfferSchema,
  OpportunityOfferSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  AdvantageSourceKind,
  AdvantageSourceSchema,
  RollMode,
} from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { nextTurn } from '../../../../../test-settle';
import { AttackSheet, type AttackSheetData } from './attack-sheet';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();
const sword = {
  key: 'attack:shortsword',
  name: 'Shortsword',
  namePt: 'Espada curta',
  attackBonus: 5,
  saveDc: 0,
  rangeFt: 5,
  longRangeFt: 0,
  damage: '1d6 + 3',
  damageTypePt: 'perfurante',
  kind: 0,
} as unknown as Attack;

const source = (textPt: string, effect: RollMode, kind = AdvantageSourceKind.UNSPECIFIED) =>
  create(AdvantageSourceSchema, { textPt, effect, kind });
const prone = source('O alvo está caído', RollMode.ADVANTAGE);
const blinded = source('Você está cego', RollMode.DISADVANTAGE);
const hidden = source(
  'Outra fonte: desvantagem',
  RollMode.DISADVANTAGE,
  AdvantageSourceKind.OTHER_SOURCE,
);

interface Offered {
  readonly rollMode?: RollMode;
  readonly sources?: readonly ReturnType<typeof source>[];
  readonly byHand?: boolean;
}

function fight(offered: Offered, revision = 1) {
  return encounter({
    revision,
    combatants: [
      combatant({
        id: 't',
        label: 'Toren',
        kind: CombatantKind.PLAYER,
        side: CombatantSide.PARTY,
        mine: true,
      }),
      combatant({ id: 'g', label: 'Goblin 1' }),
    ],
    opportunityOffers: [
      create(OpportunityOfferSchema, {
        id: 'o1',
        reactorId: 't',
        moverId: 'g',
        moverLabel: 'Goblin 1',
        forYou: true,
        byHand: offered.byHand ?? false,
        attacks: [
          {
            key: sword.key,
            namePt: sword.namePt,
            rollMode: offered.rollMode ?? RollMode.UNSPECIFIED,
            sources: [...(offered.sources ?? [])],
          },
        ],
      }),
    ],
  });
}

const answer = (revision = 2) => ({
  encounter: fight({}, revision),
  roll: {
    outcome: AttackOutcome.MISS,
    d20: { total: 9, modifier: 5, diceCount: 1, diceSides: 20, faces: [4], physical: true },
  },
  pending: undefined,
});

function open(offered: Offered, opts: { byMaster?: boolean; diceMode?: DiceMode } = {}) {
  Element.prototype.scrollTo = vi.fn() as never;
  const byMaster = opts.byMaster ?? false;
  const state = new CombatState();
  state.apply(fight(offered));
  const rollAttack = vi.fn().mockResolvedValue(answer());
  const get = vi.fn().mockResolvedValue(fight(offered));
  const data: AttackSheetData = {
    campaignId: 'c',
    encounterId: 'enc',
    attackerId: 't',
    master: byMaster,
    round: 1,
    attack: sword,
    // The mover's row of the turn options reads the square it stands on now: the offer's mode wins.
    targets: [
      {
        combatantId: 'g',
        label: 'Goblin 1',
        cover: CoverDegree.NONE,
        coverSource: CoverSource.UNSPECIFIED,
        tooFar: false,
        rollMode: RollMode.NORMAL,
        sources: [],
      },
    ] as never,
    diceMode: opts.diceMode ?? DiceMode.PHYSICAL,
    preference: DicePreference.APP,
    state,
    asReaction: true,
    opportunity: { offerId: 'o1', targetId: 'g', targetLabel: 'Goblin 1', byMaster },
  };
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      { provide: MAT_DIALOG_DATA, useValue: data },
      { provide: MatDialogRef, useValue: { close: () => undefined } },
      { provide: CombatClient, useValue: fakeCombatClient({ rollAttack, get }) },
    ],
  });
  const fixture = TestBed.createComponent(AttackSheet);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const settle = async () => {
    await nextTurn();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  const fields = () => [...el.querySelectorAll<HTMLInputElement>('.sheet__body input[type=text]')];
  const type = async (...faces: string[]) => {
    faces.forEach((face, i) => {
      fields()[i].value = face;
      fields()[i].dispatchEvent(new Event('input'));
    });
    await settle();
  };
  const press = async (label: string) => {
    [...el.querySelectorAll('button')].find((b) => plain(b.textContent).includes(label))!.click();
    await settle();
  };
  const die = (call = 0) => rollAttack.mock.calls[call][5] as unknown;
  const mode = (call = 0) => rollAttack.mock.calls[call][9] as unknown;
  const text = () => plain(el.textContent);
  const destroy = () => fixture.destroy();
  return { el, state, rollAttack, get, settle, fields, type, press, die, mode, text, destroy };
}

describe('AttackSheet: the d20 of an opportunity attack takes the mode of its offer', () => {
  for (const byMaster of [false, true]) {
    const who = byMaster ? 'the master' : 'the player';

    it(`asks ${who} the pair with advantage and counts the higher`, async () => {
      const s = open({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, { byMaster });
      expect(s.fields()).toHaveLength(2);
      expect(s.text()).toContain('O alvo está caído');
      expect(s.text()).toContain('Conta o maior.');
      await s.type('4', '17');
      await s.press('Confirmar');
      expect(s.die()).toEqual({ faces: [4, 17] });
      expect(s.mode()).toBeUndefined();
    });

    it(`asks ${who} the pair with disadvantage and counts the lower`, async () => {
      const s = open({ rollMode: RollMode.DISADVANTAGE, sources: [blinded] }, { byMaster });
      expect(s.fields()).toHaveLength(2);
      expect(s.text()).toContain('Você está cego');
      expect(s.text()).toContain('Conta o menor.');
      await s.type('4', '17');
      await s.press('Confirmar');
      expect(s.die()).toEqual({ faces: [4, 17] });
    });

    it(`asks ${who} one die with both, and lists both sources`, async () => {
      const s = open({ rollMode: RollMode.NORMAL, sources: [prone, blinded] }, { byMaster });
      expect(s.fields()).toHaveLength(1);
      expect(s.text()).toContain('O alvo está caído');
      expect(s.text()).toContain('Você está cego');
      await s.type('12');
      await s.press('Confirmar');
      expect(s.die()).toEqual({ face: 12 });
    });
  }

  it('lists a source the reader does not see as "Outra fonte"', () => {
    const s = open({ rollMode: RollMode.DISADVANTAGE, sources: [hidden] });
    expect(s.text()).toContain('Outra fonte: desvantagem');
    expect(s.fields()).toHaveLength(2);
  });

  it('takes the mode of an offer made by hand', async () => {
    const s = open({ rollMode: RollMode.DISADVANTAGE, sources: [blinded], byHand: true });
    expect(s.fields()).toHaveLength(2);
    await s.type('8', '9');
    await s.press('Confirmar');
    expect(s.die()).toEqual({ faces: [8, 9] });
  });

  it('asks one die when the server says no mode', async () => {
    const s = open({});
    expect(s.fields()).toHaveLength(1);
    await s.type('12');
    await s.press('Confirmar');
    expect(s.die()).toEqual({ face: 12 });
  });

  it('rolls in the app as before, with the pair on the button when the offer has a mode', async () => {
    const normal = open({ rollMode: RollMode.NORMAL }, { diceMode: DiceMode.APP });
    await normal.press('Rolar no app');
    expect(normal.die()).toEqual({ inApp: true });
    expect(normal.mode()).toBeUndefined();

    const s = open({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, { diceMode: DiceMode.APP });
    await s.press('Rolar 2d20 no app');
    expect(s.die()).toEqual({ inApp: true });
    expect(s.mode()).toBeUndefined();
  });

  it('follows the offer as the fight changes before the dice are sent', async () => {
    const s = open({ rollMode: RollMode.NORMAL });
    s.state.apply(fight({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, 5));
    await s.settle();
    expect(s.fields()).toHaveLength(2);
  });

  it('keeps the die typed and says so when the mode changes to the pair while nothing was tapped', async () => {
    const s = open({ rollMode: RollMode.NORMAL });
    await s.type('12');
    s.state.apply(fight({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, 5));
    await s.settle();
    expect(s.fields().map((f) => f.value)).toEqual(['12', '']);
    expect(s.text()).toContain('O ataque leva dois d20: digite os dois.');
  });

  it('says nothing of the dice over a held question, whatever is typed there', async () => {
    const s = open({ rollMode: RollMode.NORMAL });
    const d20 = create(DiceRollSchema, { diceCount: 1, diceSides: 20, faces: [1], modifier: 5 });
    s.rollAttack.mockResolvedValueOnce({
      encounter: fight({}),
      roll: create(AttackRollSchema, { attackKey: sword.key, d20 }),
      pending: undefined,
      held: create(HeldRollOfferSchema, {
        holdId: 'h1',
        kind: HeldRollKind.WEAPON_ATTACK,
        d20,
        question: { case: 'lucky', value: { luckyIndex: 0 } },
        attackKey: sword.key,
        targetId: 'g',
      }),
    });
    await s.type('1');
    await s.press('Confirmar');
    expect(s.text()).toContain('Tirou 1: rolar de novo?');
    const field = s.el.querySelector<HTMLInputElement>('[data-roll] input')!;
    field.value = '12';
    field.dispatchEvent(new Event('input'));
    s.state.apply(fight({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, 5));
    await s.settle();
    expect(s.text()).not.toContain('O ataque leva dois d20');
    expect(field.value).toBe('12');
  });

  it('keeps the first face and says so when the pair changes to one die by itself', async () => {
    const s = open({ rollMode: RollMode.DISADVANTAGE, sources: [blinded] });
    await s.type('4', '17');
    s.state.apply(fight({ rollMode: RollMode.NORMAL }, 5));
    await s.settle();
    expect(s.fields().map((f) => f.value)).toEqual(['4']);
    expect(s.text()).toContain('O ataque leva só um d20: digite de novo.');
  });

  it('says nothing about a change of mode when nothing was typed', async () => {
    const s = open({ rollMode: RollMode.NORMAL });
    s.state.apply(fight({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, 5));
    await s.settle();
    expect(s.fields()).toHaveLength(2);
    expect(s.el.querySelector('[role=alert]')).toBeNull();
  });

  for (const [gone, without] of [
    ['the offer left the list', { opportunityOffers: [] }],
    ['the attack left the offer', { opportunityOffers: [{ id: 'o1', attacks: [] }] }],
  ] as const) {
    it(`keeps the dice of the last mode read when ${gone}, and the refusal says the rest`, async () => {
      const s = open({ rollMode: RollMode.ADVANTAGE, sources: [prone] });
      await s.type('4', '17');
      s.state.apply(encounter({ ...without, revision: 5 } as never));
      s.get.mockResolvedValue(encounter({ ...without, revision: 5 } as never));
      await s.settle();
      expect(s.fields().map((f) => f.value)).toEqual(['4', '17']);
      expect(s.text()).toContain('O alvo está caído');
      s.rollAttack.mockRejectedValueOnce(
        new ConnectError('the roll takes 1 d20', Code.InvalidArgument),
      );
      await s.press('Confirmar');
      expect(s.el.querySelector('[role=alert]')).not.toBeNull();
      expect(s.fields().map((f) => f.value)).toEqual(['4', '17']);
    });
  }

  it('is busy while the fight is read again after a refusal, and nothing breaks if the sheet goes meanwhile', async () => {
    const s = open({ rollMode: RollMode.NORMAL });
    s.rollAttack.mockRejectedValueOnce(
      new ConnectError('the roll takes 2 d20', Code.InvalidArgument),
    );
    let arrive: (e: ReturnType<typeof fight>) => void = () => undefined;
    s.get.mockReturnValue(new Promise((resolve) => (arrive = resolve)));
    await s.type('12');
    await s.press('Confirmar');
    expect(s.el.querySelector<HTMLButtonElement>('.sheet__close')!.disabled).toBe(true);
    await s.press('Confirmar');
    expect(s.rollAttack).toHaveBeenCalledTimes(1);
    s.destroy();
    arrive(fight({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, 5));
    await nextTurn();
  });

  it('reads the fight again after a refusal of the number of dice and keeps the die typed', async () => {
    const s = open({ rollMode: RollMode.NORMAL });
    s.rollAttack.mockRejectedValueOnce(
      new ConnectError('the roll takes 2 d20', Code.InvalidArgument),
    );
    s.get.mockResolvedValue(fight({ rollMode: RollMode.ADVANTAGE, sources: [prone] }, 5));
    await s.type('12');
    await s.press('Confirmar');
    expect(s.get).toHaveBeenCalledWith('c');
    expect(s.text()).toContain('O ataque leva dois d20: digite os dois.');
    expect(s.text()).toContain('O alvo está caído');
    expect(s.fields().map((f) => f.value)).toEqual(['12', '']);
    await s.type('12', '18');
    await s.press('Confirmar');
    expect(s.die(1)).toEqual({ faces: [12, 18] });
  });

  it('asks one die again, keeping the first typed, when the pair is no longer taken', async () => {
    const s = open({ rollMode: RollMode.DISADVANTAGE, sources: [blinded] });
    s.rollAttack.mockRejectedValueOnce(
      new ConnectError('the roll takes 1 d20', Code.InvalidArgument),
    );
    s.get.mockResolvedValue(fight({ rollMode: RollMode.NORMAL }, 5));
    await s.type('12', '18');
    await s.press('Confirmar');
    expect(s.text()).toContain('O ataque leva só um d20: digite de novo.');
    expect(s.fields().map((f) => f.value)).toEqual(['12']);
  });

  it('keeps the refusal in words when the fight cannot be read', async () => {
    const s = open({ rollMode: RollMode.NORMAL });
    s.rollAttack.mockRejectedValueOnce(
      new ConnectError('the roll takes 2 d20', Code.InvalidArgument),
    );
    s.get.mockRejectedValue(new Error('offline'));
    await s.type('12');
    await s.press('Confirmar');
    expect(s.el.querySelector('[role=alert]')).not.toBeNull();
    expect(s.fields().map((f) => f.value)).toEqual(['12']);
  });
});
