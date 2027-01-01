import { OverlayContainer } from '@angular/cdk/overlay';
import { create } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';
import { TestBed } from '@angular/core/testing';

import {
  CombatantKind,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { PendingDamages } from './pending-damages';

const hp = { hitPointsCurrent: 33, hitPointsMax: 33, hitPointsTemporary: 0 };
const enc = encounter({
  currentCombatantId: 'ogro',
  combatants: [
    combatant({ id: 'ogro', label: 'Ogro' }),
    combatant({ id: 'brisa', label: 'Brisa', kind: CombatantKind.PLAYER, ...hp } as never),
    combatant({ id: 'folha', label: 'Folha', kind: CombatantKind.PLAYER, ...hp } as never),
    combatant({ id: 'toren', label: 'Toren', kind: CombatantKind.PLAYER, ...hp } as never),
    combatant({ id: 'gob', label: 'Goblin 1', ...hp } as never),
  ],
} as never);

const damage = (id: string, targetId: string, over: object = {}) =>
  create(PendingDamageSchema, {
    id,
    targetId,
    attackerId: 'ogro',
    attackKey: 'spell:cone-of-cold',
    actionNamePt: 'Cone de Frio',
    castId: 'cone',
    damageTypeKey: 'damage-type:cold',
    damageTypePt: 'frio',
    diceCount: 8,
    diceSides: 8,
    status: PendingDamageStatus.ROLLED,
    roll: { diceCount: 8, diceSides: 8, faces: [6, 3, 8, 5, 2, 7, 4, 4], total: 39 },
    amount: 39,
    ...over,
  } as never);

const resisted = {
  half: true,
  amount: 19,
  amountAfterSteps: 9,
  steps: [{ labelPt: 'Resistência a frio (draconato)', before: 19, after: 9 }],
};
const cone = () => [
  damage('t', 'toren', resisted),
  damage('b', 'brisa'),
  damage('f', 'folha', { half: true, amount: 19 }),
];

describe('PendingDamages: one card for one roll', () => {
  const api = { rollDamage: vi.fn(), applyDamage: vi.fn(), discardDamage: vi.fn() };

  beforeEach(() => {
    api.rollDamage.mockReset();
    api.applyDamage.mockReset();
    api.discardDamage.mockReset();
  });

  function setup(pendings: unknown[]) {
    TestBed.configureTestingModule({
      providers: [{ provide: CombatClient, useValue: fakeCombatClient(api) }],
    });
    const fixture = TestBed.createComponent(PendingDamages);
    let list = pendings as ReturnType<typeof damage>[];
    const set = (next: ReturnType<typeof damage>[]) => {
      list = next;
      fixture.componentRef.setInput('pendings', list);
    };
    set(list);
    fixture.componentRef.setInput('encounter', enc);
    fixture.componentRef.setInput('campaignId', 'camp');
    fixture.componentRef.setInput('state', new CombatState());
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const overlay = TestBed.inject(OverlayContainer).getContainerElement();
    const flat = (n: Element) => n.textContent!.replace(/\s+/g, ' ').trim();
    const settle = async () => {
      await fixture.whenStable();
      fixture.detectChanges();
      await fixture.whenStable();
    };
    const button = (name: string, root: Element = el) =>
      Array.from(root.querySelectorAll('button')).find((b) => flat(b).includes(name))!;
    return {
      el,
      overlay,
      settle,
      button,
      text: () => flat(el),
      cards: () => Array.from(el.querySelectorAll('.dmg')),
      rows: () => Array.from(el.querySelectorAll('.who > li')).map(flat),
      more: (id: string) => el.querySelector<HTMLButtonElement>(`[data-row-menu="${id}"]`)!,
      /** The server's answer: the damage of `id` leaves the list. */
      answers: (mock: { mockImplementation: (f: (...args: string[]) => unknown) => unknown }) =>
        mock.mockImplementation(async (_c, _e, id) => {
          const gone = list.find((p) => p.id === id)!;
          set(list.filter((p) => p.id !== id));
          return { encounter: enc, pending: gone, cast: [] };
        }),
      set,
    };
  }

  it('shows one card with a row for each target, in the order of the fight, the half counted once', () => {
    const s = setup(cone());
    expect(s.cards()).toHaveLength(1);
    expect(s.text()).toContain('Cone de Frio do Ogro');
    expect(s.text()).toContain('= 39 de frio');
    expect(s.button('Aplicar nos 3')).toBeTruthy();
    const [brisa, folha, toren] = s.rows();
    expect(brisa).toContain('Brisa · dano inteiro');
    expect(brisa).toContain('33 de 33 PV, depois 0');
    expect(brisa).toContain('39');
    expect(folha).toContain('Folha · metade');
    expect(folha).toContain('33 de 33 PV, depois 14');
    expect(toren).toContain('Resistência a frio (draconato): 19 → 9');
    expect(toren).toContain('33 de 33 PV, depois 24');
  });

  it('gives two cards to two damage types of one cast, each with its dice and who takes what', () => {
    const ice = (id: string, target: string, type: string, count: number, sides: number) =>
      damage(id, target, {
        castId: 'storm',
        actionNamePt: 'Tempestade de Gelo',
        attackerId: 'folha',
        damageTypeKey: type,
        damageTypePt: type === 'damage-type:cold' ? 'frio' : 'concussão',
        diceCount: count,
        diceSides: sides,
        status: PendingDamageStatus.AWAITING_ROLL,
        half: target === 'toren',
        roll: undefined,
        amount: 0,
      });
    const s = setup(
      ['brisa', 'toren'].flatMap((t) => [
        ice(`${t}-b`, t, 'damage-type:bludgeoning', 2, 8),
        ice(`${t}-c`, t, 'damage-type:cold', 4, 6),
      ]),
    );
    const [bludgeoning, cold] = s.cards().map((c) => c.textContent!.replace(/\s+/g, ' '));
    expect(s.cards()).toHaveLength(2);
    expect(bludgeoning).toContain('Tempestade de Gelo de Folha');
    expect(bludgeoning).toContain('2d8 de concussão');
    expect(cold).toContain('4d6 de frio');
    expect(cold).toContain('uma rolagem só, para os 2');
    expect(cold).toContain('Dano inteiroBrisa');
    expect(cold).toContain('MetadeToren');
  });

  it('rolls once, and ends in one line when the roll lands on creatures of the master alone', async () => {
    const waiting = { status: PendingDamageStatus.AWAITING_ROLL, roll: undefined, amount: 0 };
    const s = setup([damage('g', 'gob', waiting), damage('o', 'ogro', waiting)]);
    const landed = (id: string, target: string) =>
      damage(id, target, { status: PendingDamageStatus.APPLIED });
    api.rollDamage.mockImplementation(async () => {
      s.set([]);
      return { encounter: enc, pending: landed('o', 'ogro'), cast: [landed('g', 'gob')] };
    });
    s.button('Rolar dano').click();
    await s.settle();
    expect(api.rollDamage).toHaveBeenCalledTimes(1);
    expect(s.cards()).toHaveLength(0);
    expect(s.text()).toContain('Dano aplicado em Ogro e Goblin 1.');
  });

  it('applies in the order of the fight, once for a double press, and stops at a failure', async () => {
    const s = setup(cone());
    const [card, toren] = [s.cards()[0], s.more('t')];
    s.answers(api.applyDamage);
    const answer = api.applyDamage.getMockImplementation() as (...args: unknown[]) => void;
    api.applyDamage.mockImplementationOnce(answer);
    api.applyDamage.mockImplementationOnce(async () => {
      throw new ConnectError('no', Code.Internal);
    });
    const all = s.button('Aplicar nos 3');
    all.click();
    all.click();
    await s.settle();
    expect(api.applyDamage.mock.calls.map((c) => c[2])).toEqual(['b', 'f']);
    expect(s.cards()[0]).toBe(card);
    expect(s.more('t')).toBe(toren);
    expect(s.rows()[0]).toContain('39 aplicado');
    expect(s.el.querySelector('.dmg [role=alert]')).toBeTruthy();
    expect(s.button('Aplicar nos outros 2')).toBeTruthy();
    s.button('Aplicar nos outros 2').click();
    await s.settle();
    expect(api.applyDamage.mock.calls.map((c) => c[2])).toEqual(['b', 'f', 'f', 't']);
    expect(s.cards()).toHaveLength(0);
    expect(s.text()).toContain('Dano aplicado em Brisa, Folha e Toren.');
  });

  it('applies one from its row, keeps the card for the one left and moves the focus', async () => {
    const s = setup([damage('b', 'brisa'), damage('f', 'folha')]);
    const card = s.cards()[0];
    s.answers(api.applyDamage);
    s.more('b').click();
    await s.settle();
    s.button('Aplicar só em Brisa', s.overlay).click();
    await s.settle();
    await s.settle();
    expect(s.cards()[0]).toBe(card);
    expect(s.rows()[0]).toContain('39 aplicado');
    expect(s.button('Aplicar em Folha')).toBeTruthy();
    expect(document.activeElement).toBe(s.more('f'));
  });

  it('asks in place before it applies the damage to nobody', async () => {
    const s = setup(cone());
    s.answers(api.discardDamage);
    s.el.querySelector<HTMLButtonElement>('[aria-label="Mais ações de Cone de Frio"]')!.click();
    await s.settle();
    s.button('Não aplicar em ninguém', s.overlay).click();
    await s.settle();
    expect(s.text()).toContain('Descartar o dano em 3?');
    expect(api.discardDamage).not.toHaveBeenCalled();
    s.button('Descartar').click();
    await s.settle();
    expect(api.discardDamage.mock.calls.map((c) => c[2])).toEqual(['b', 'f', 't']);
    expect(s.text()).toContain('Dano não aplicado.');
  });

  it('groups the breath of a creature, and heals with the words of a healing', () => {
    const breath = (id: string, target: string) =>
      damage(id, target, { attackKey: 'monster:red-dragon#breath', actionNamePt: 'Sopro de Fogo' });
    const s = setup([breath('b', 'brisa'), breath('f', 'folha')]);
    expect(s.cards()).toHaveLength(1);
    expect(s.text()).toContain('Sopro de Fogo do Ogro');
    const heal = {
      healing: true,
      status: PendingDamageStatus.AWAITING_ROLL,
      roll: undefined,
      damageTypeKey: '',
      damageTypePt: '',
    };
    s.set([damage('b', 'brisa', heal), damage('f', 'folha', heal)]);
    TestBed.tick();
    expect(s.button('Rolar cura')).toBeTruthy();
    expect(s.text()).toContain('CuraBrisa e Folha');
  });

  it('keeps apart the damages rolled apart, each titled with its target, and one target as today', () => {
    const dart = (id: string, target: string) =>
      damage(id, target, {
        castId: '',
        attackerId: 'folha',
        actionNamePt: 'Mísseis Mágicos',
        status: PendingDamageStatus.AWAITING_ROLL,
        roll: undefined,
      });
    const s = setup([dart('b', 'brisa'), dart('t', 'toren')]);
    expect(s.cards()).toHaveLength(2);
    expect(s.text()).toContain('Mísseis Mágicos de Folha em Brisa');
    expect(s.text()).toContain('Mísseis Mágicos de Folha em Toren');
    s.set([damage('b', 'brisa')]);
    TestBed.tick();
    expect(s.text()).toContain('Cone de Frio do Ogro em Brisa');
    expect(s.button('Aplicar 39 de dano')).toBeTruthy();
  });
});
