import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { AttackOutcome, PendingDamageStatus } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { settle, stubScrollIntoView } from '../../../../../test-settle';
import { NpcCard } from './npc-card';

// The master attacks without scrolling: the form comes first and folds the choice of the d20; a damage that waits takes
// its place under the name, and what was settled is one line over the form that came back.

const goblin = combatant({ id: 'npc', label: 'Goblin' });
const toren = combatant({ id: 't1', label: 'Toren', hitPointsCurrent: 18, hitPointsMax: 33 });
const hurt = combatant({ id: 't1', label: 'Toren', hitPointsCurrent: 5, hitPointsMax: 33 });

const pending = {
  id: 'p1',
  attackerId: 'npc',
  targetId: 't1',
  attackKey: 'a1',
  status: PendingDamageStatus.ROLLED,
  amount: 13,
  diceCount: 1,
  diceSides: 12,
  bonus: 2,
  parts: [],
  partRolls: [],
};

const options = (pendings: unknown[] = [], rollMode = RollMode.NORMAL) =>
  ({
    options: {
      attacks: [
        {
          attack: {
            key: 'a1',
            saveDc: 0,
            attackBonus: 4,
            namePt: 'Clava grande',
            damage: '1d12',
            damageTypePt: 'concussão',
          },
        },
      ],
    },
    attackTargets: [
      { attackKey: 'a1', targets: [{ combatantId: 't1', label: 'Toren', rollMode }] },
    ],
    spellTargets: [],
    pendingDamages: pendings,
  }) as never;

const roll = (outcome: AttackOutcome) => ({
  attackKey: 'a1',
  targetId: 't1',
  outcome,
  d20: {
    total: outcome === AttackOutcome.HIT ? 19 : 9,
    faces: [15],
    diceCount: 1,
    diceSides: 20,
    modifier: 4,
    physical: false,
  },
  targetArmorClass: 14,
});

async function render(
  outcome: AttackOutcome,
  mode = RollMode.NORMAL,
  over: Record<string, unknown> = {},
) {
  const enc = encounter({ combatants: [goblin, toren] });
  const hit = outcome === AttackOutcome.HIT;
  const rollAttack = vi.fn(async () => ({
    roll: roll(outcome),
    pending: hit ? pending : undefined,
    encounter: enc,
  }));
  const applyDamage = vi.fn(async () => ({
    pending: { ...pending, status: PendingDamageStatus.APPLIED },
    encounter: encounter({ combatants: [goblin, hurt] }),
  }));
  TestBed.resetTestingModule();
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: CombatClient, useValue: fakeCombatClient({ rollAttack, applyDamage, ...over }) },
    ],
  });
  const state = new CombatState();
  state.apply(enc);
  const fixture = TestBed.createComponent(NpcCard);
  fixture.componentRef.setInput('campaignId', 'c');
  fixture.componentRef.setInput('encounter', enc);
  fixture.componentRef.setInput('subject', goblin);
  fixture.componentRef.setInput('state', state);
  fixture.componentRef.setInput('options', options([], mode));
  await settle(fixture);
  return { fixture, rollAttack, applyDamage, el: fixture.nativeElement as HTMLElement };
}

const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();
const button = (el: HTMLElement, words: string) =>
  Array.from(el.querySelectorAll('button')).find((b) => text(b).includes(words))!;
const fold = (el: HTMLElement) => el.querySelector<HTMLElement>('app-fold.aim__how')!;

function tap(target: HTMLElement, detail: number) {
  target.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }));
}

async function rollIt(
  fixture: ComponentFixture<NpcCard>,
  after: unknown[],
  mode = RollMode.NORMAL,
) {
  button(fixture.nativeElement, 'Rolar ataque').click();
  await settle(fixture, 2);
  fixture.componentRef.setInput('options', options(after, mode));
  await settle(fixture);
}

describe('NpcCard: "Como rolar o d20" is a folded row', () => {
  it('tells the mode in its note and keeps the radios folded', async () => {
    const { el } = await render(AttackOutcome.HIT);
    expect(text(fold(el))).toContain('Como rolar o d20');
    expect(text(fold(el))).toContain('Normal, sugerido');
    expect(el.querySelector('input[type="radio"][name^="roll-mode"]')).toBeNull();
  });

  it('says the suggestion, and the master’s change once he makes it', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT, RollMode.ADVANTAGE);
    expect(text(fold(el))).toContain('Vantagem, sugerido');
    fold(el).querySelector('button')!.click();
    await settle(fixture);
    el.querySelectorAll<HTMLInputElement>('input[type="radio"][name^="roll-mode"]')[0].click();
    await settle(fixture);
    const field = el.querySelector<HTMLInputElement>('.reason__field')!;
    field.value = 'esta no escuro';
    field.dispatchEvent(new Event('input'));
    await settle(fixture);
    expect(text(fold(el))).toContain('Normal, escolhido por você');
  });

  it('cannot be folded while "Motivo" is missing', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    fold(el).querySelector('button')!.click();
    await settle(fixture);
    el.querySelectorAll<HTMLInputElement>('input[type="radio"][name^="roll-mode"]')[1].click();
    await settle(fixture);
    expect(fold(el).querySelector('.mr-fold__button')).toBeNull();
    const field = el.querySelector<HTMLInputElement>('.reason__field')!;
    expect(field).not.toBeNull();

    field.value = 'terreno alto';
    field.dispatchEvent(new Event('input'));
    await settle(fixture);
    // With the reason written it folds again, and stays open until he folds it.
    expect(el.querySelector('.reason__field')).not.toBeNull();
    fold(el).querySelector('button')!.click();
    await settle(fixture);
    expect(el.querySelector('.reason__field')).toBeNull();
    expect(text(fold(el))).toContain('Vantagem, escolhida por você');
  });
});

describe('NpcCard: a damage that waits takes the form’s place', () => {
  it('shows the result under the name, and no form', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    await rollIt(fixture, [pending]);
    expect(el.querySelector('.aim')).toBeNull();
    expect(el.querySelector('app-attack-choice')).toBeNull();
    const parts = Array.from(
      el.querySelectorAll('.card__who, app-npc-result, app-pending-damages .dmg, app-npc-numbers'),
    ).map((n) => (n.matches('.card__who') ? 'who' : n.matches('.dmg') ? 'dmg' : n.localName));
    expect(parts).toEqual(['who', 'app-npc-result', 'dmg', 'app-npc-numbers']);
  });

  it('gives the form back under one line once applied', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    await rollIt(fixture, [pending]);
    button(el, 'Aplicar 13 de dano').click();
    await settle(fixture, 2);
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture);
    const line = el.querySelector('app-npc-result [role="status"]')!;
    expect(text(line)).toContain('Clava grande em Toren: 19, acertou. Dano de 13 aplicado.');
    expect(text(line.querySelector('small'))).toBe('Toren: 5 de 33 PV');
    expect(text(line.querySelector('mat-icon'))).toBe('check');
    expect(el.querySelector('.aim')).not.toBeNull();
    expect(el.querySelectorAll('.settled')).toHaveLength(0);
  });

  it('keeps the form under one line on a miss', async () => {
    const { fixture, el } = await render(AttackOutcome.MISS);
    await rollIt(fixture, []);
    const line = el.querySelector('app-npc-result [role="status"]');
    expect(text(line)).toContain('Clava grande em Toren: 9, errou contra CA 14.');
    expect(el.querySelector('.aim')).not.toBeNull();
  });

  it('does not let the second tap of a double click apply the damage', async () => {
    const { fixture, applyDamage, el } = await render(AttackOutcome.HIT);
    tap(button(el, 'Rolar ataque'), 1);
    await settle(fixture, 2);
    fixture.componentRef.setInput('options', options([pending]));
    await settle(fixture);
    tap(button(el, 'Aplicar 13 de dano'), 2);
    await settle(fixture, 2);
    expect(applyDamage).not.toHaveBeenCalled();
    tap(button(el, 'Aplicar 13 de dano'), 1);
    await settle(fixture, 2);
    expect(applyDamage).toHaveBeenCalledTimes(1);
  });
});

/** The live regions that say a damage was done with, whatever part of the card they are in. */
const saidDone = (el: HTMLElement) =>
  Array.from(el.querySelectorAll('[role="status"]'))
    .map((n) => text(n))
    .filter((t) => /aplicado|descartado/.test(t));

async function applyIt(fixture: ComponentFixture<NpcCard>, words = 'Aplicar 13 de dano') {
  const apply = button(fixture.nativeElement, words);
  apply.focus();
  apply.click();
  await settle(fixture, 2);
}

describe('NpcCard: one announcement for a damage that is done with', () => {
  it('drops the block and says the line at once, before the options are read again', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    await rollIt(fixture, [pending]);
    await applyIt(fixture);
    expect(el.querySelector('.dmg')).toBeNull();
    expect(saidDone(el)).toHaveLength(1);
    expect(saidDone(el)[0]).toContain('Clava grande em Toren: 19, acertou. Dano de 13 aplicado.');
    expect(el.querySelector('.settled')).toBeNull();
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture);
    expect(saidDone(el)).toHaveLength(1);
  });

  it('never shows the note of the first hit under the damage of the next one', async () => {
    const second = { ...pending, id: 'p2', amount: 7 };
    const { fixture, rollAttack, el } = await render(AttackOutcome.HIT);
    await rollIt(fixture, [pending]);
    await applyIt(fixture);
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture);
    rollAttack.mockResolvedValueOnce({
      roll: roll(AttackOutcome.HIT),
      pending: second,
      encounter: encounter({ combatants: [goblin, hurt] }),
    });
    button(el, 'Rolar ataque').click();
    await settle(fixture, 2);
    expect(saidDone(el)).toHaveLength(0);
    fixture.componentRef.setInput('options', options([second]));
    await settle(fixture);
    expect(saidDone(el)).toHaveLength(0);
    expect(el.querySelector('.settled')).toBeNull();
  });

  it('says the line once the damage of a roll that a reaction held is applied', async () => {
    const held = { ...roll(AttackOutcome.HIT), heldForReaction: true };
    const { fixture, el } = await render(AttackOutcome.HIT, RollMode.NORMAL, {
      rollAttack: vi.fn(async () => ({
        roll: held,
        encounter: encounter({ combatants: [goblin, toren] }),
      })),
    });
    await rollIt(fixture, [pending]);
    await applyIt(fixture);
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture);
    expect(text(el.querySelector('app-npc-result .last'))).toContain(
      'Clava grande em Toren: Dano de 13 aplicado.',
    );
    expect(saidDone(el)).toHaveLength(1);
  });

  it('gives the form back with no line when the damage is not there on the re-read', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    button(el, 'Rolar ataque').click();
    await settle(fixture, 2);
    fixture.componentRef.setInput('reading', true);
    await settle(fixture);
    expect(el.querySelector('.aim')).toBeNull();
    // The answer of the read asked after the roll: another screen has settled the damage meanwhile.
    fixture.componentRef.setInput('options', options([]));
    fixture.componentRef.setInput('reading', false);
    await settle(fixture);
    expect(el.querySelector('.aim')).not.toBeNull();
    expect(el.querySelector('app-npc-result .last')).toBeNull();
    expect(text(el.querySelector('app-npc-result'))).not.toContain('acertou');
  });

  it('names the attack and the target of a damage that waits after a reload', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    fixture.componentRef.setInput(
      'options',
      options([{ ...pending, status: PendingDamageStatus.AWAITING_ROLL }]),
    );
    await settle(fixture);
    expect(text(el.querySelector('app-npc-result .dmg'))).toContain('Clava grande em Toren');
    expect(button(el, 'Rolar dano')).toBeDefined();
  });
});

describe('NpcCard: the card of a damage for several', () => {
  const lira = combatant({ id: 't2', label: 'Lira', hitPointsCurrent: 9, hitPointsMax: 9 });
  const both = encounter({ combatants: [goblin, toren, lira] });
  const of = (id: string, targetId: string) => ({
    ...pending,
    id,
    targetId,
    attackKey: 'spell:cone',
    actionNamePt: 'Cone de Frio',
    castId: 'cone',
    damageTypeKey: 'cold',
    steps: [],
  });
  const waiting = [of('p1', 't1'), of('p2', 't2')];
  const answer = (id: string) => ({
    pending: {
      ...of(id, 't1'),
      status: PendingDamageStatus.APPLIED,
    },
    encounter: both,
  });

  async function several(applyDamage: unknown) {
    const { fixture, el } = await render(AttackOutcome.HIT, RollMode.NORMAL, { applyDamage });
    fixture.componentRef.setInput('encounter', both);
    fixture.componentRef.setInput('options', options(waiting));
    await settle(fixture);
    return { fixture, el };
  }

  it('ends with its own line in sight, read once and with the focus, over the form that came back', async () => {
    const { fixture, el } = await several(vi.fn(async (_c, _e, id: string) => answer(id)));
    expect(el.querySelectorAll('app-pending-damages .dmg')).toHaveLength(1);
    expect(el.querySelector('.aim')).toBeNull();
    await applyIt(fixture, 'Aplicar nos 2');
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture, 2);
    const closing = el.querySelector<HTMLElement>('.settled')!;
    expect(text(closing)).toContain('Dano aplicado em Toren e Lira.');
    expect(closing.closest('.mr-visually-hidden')).toBeNull();
    expect(document.activeElement).toBe(closing);
    expect(saidDone(el)).toHaveLength(0);
    expect(el.querySelector('.aim')).not.toBeNull();
  });

  it('gives a single damage its one line in the card, with the focus on the form and no second note', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    await rollIt(fixture, [pending]);
    await applyIt(fixture);
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture, 2);
    expect(el.querySelector('.settled')).toBeNull();
    expect(saidDone(el)).toHaveLength(1);
    expect(document.activeElement).toBe(el.querySelector('app-attack-choice input:checked'));
  });

  it('keeps its line after a single damage was settled before it on the same turn', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT, RollMode.NORMAL, {
      applyDamage: vi.fn(async (_c, _e, id: string) => answer(id)),
    });
    await rollIt(fixture, [pending]);
    await applyIt(fixture);
    fixture.componentRef.setInput('encounter', both);
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture);
    fixture.componentRef.setInput('options', options([of('p3', 't1'), of('p2', 't2')]));
    await settle(fixture);
    await applyIt(fixture, 'Aplicar nos 2');
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture, 2);
    expect(text(el.querySelector('.settled'))).toContain('Dano aplicado em Toren e Lira.');
    expect(el.querySelector('app-npc-result .last')).toBeNull();
  });
});

describe('NpcCard: the master sees what his own press gave', () => {
  const heads = (scroll: { mock: { contexts: unknown[] } }) =>
    scroll.mock.contexts.map((c) => (c as Element).className);

  it('brings the head of the result into view after the roll, moving as little as it can', async () => {
    const scroll = stubScrollIntoView();
    const { fixture } = await render(AttackOutcome.HIT);
    expect(scroll).not.toHaveBeenCalled();
    await rollIt(fixture, [pending]);
    expect(heads(scroll)).toEqual(['res__head']);
    expect(scroll).toHaveBeenCalledWith({ block: 'nearest', inline: 'nearest' });
  });

  it('brings the line into view after "Aplicar"', async () => {
    const scroll = stubScrollIntoView();
    const { fixture } = await render(AttackOutcome.HIT);
    await rollIt(fixture, [pending]);
    scroll.mockClear();
    await applyIt(fixture);
    expect(heads(scroll)).toEqual(['last']);
  });

  it('moves nothing for what only arrives from the table', async () => {
    const scroll = stubScrollIntoView();
    const { fixture } = await render(AttackOutcome.HIT);
    fixture.componentRef.setInput('options', options([pending]));
    await settle(fixture);
    fixture.componentRef.setInput('options', options([]));
    await settle(fixture);
    expect(scroll).not.toHaveBeenCalled();
  });
});

describe('NpcCard: the focus after the press that removed its button', () => {
  const chosen = (el: HTMLElement) =>
    el.querySelector<HTMLInputElement>('app-attack-choice input[type="radio"]:checked');

  it('goes to the chosen attack after "Aplicar"', async () => {
    const { fixture, el } = await render(AttackOutcome.HIT);
    await rollIt(fixture, [pending]);
    await applyIt(fixture);
    expect(chosen(el)).not.toBeNull();
    expect(document.activeElement).toBe(chosen(el));
  });

  it('goes to the chosen attack after "Descartar"', async () => {
    const discardDamage = vi.fn(async () => ({
      encounter: encounter({ combatants: [goblin, toren] }),
    }));
    const { fixture, el } = await render(AttackOutcome.HIT, RollMode.NORMAL, { discardDamage });
    await rollIt(fixture, [pending]);
    button(el, 'Não aplicar').click();
    await settle(fixture);
    await applyIt(fixture, 'Descartar');
    expect(document.activeElement).toBe(chosen(el));
  });

  it('goes to the chosen attack after a "Rolar dano" that applies at once', async () => {
    const rollDamage = vi.fn(async () => ({
      pending: { ...pending, status: PendingDamageStatus.APPLIED },
      encounter: encounter({ combatants: [goblin, hurt] }),
    }));
    const { fixture, el } = await render(AttackOutcome.HIT, RollMode.NORMAL, { rollDamage });
    await rollIt(fixture, [{ ...pending, status: PendingDamageStatus.AWAITING_ROLL }]);
    await applyIt(fixture, 'Rolar dano');
    expect(document.activeElement).toBe(chosen(el));
  });

  it('goes to the head of the sum that "Tirar" on an applied damage asks for', async () => {
    const part = (over: Record<string, unknown>) => ({
      key: 'weapon',
      labelPt: 'Clava grande',
      diceCount: 1,
      diceSides: 12,
      flat: 2,
      damageTypeKey: 'damage-type:bludgeoning',
      damageTypePt: 'concussão',
      choosable: false,
      selected: false,
      available: false,
      auto: false,
      ...over,
    });
    const extra = part({
      key: 'sneak-attack',
      labelPt: 'Ataque Furtivo',
      diceCount: 2,
      diceSides: 6,
      flat: 0,
      choosable: true,
      selected: true,
      available: true,
    });
    const rolled = (over: Record<string, unknown>) => ({
      partKey: 'weapon',
      labelPt: 'Clava grande',
      diceCount: 1,
      diceSides: 12,
      faces: [],
      flat: 2,
      sum: 13,
      counted: true,
      damageTypeKey: 'damage-type:bludgeoning',
      rerolled: [],
      hitEffect: false,
      ...over,
    });
    const applied = {
      ...pending,
      status: PendingDamageStatus.APPLIED,
      steps: [],
      parts: [part({}), extra],
      partRolls: [
        rolled({}),
        rolled({ partKey: 'sneak-attack', labelPt: 'Ataque Furtivo', flat: 0, sum: 0 }),
      ],
    };
    const waiting = {
      ...applied,
      status: PendingDamageStatus.AWAITING_GROUP_SUM,
      awaitedDamageTypeKey: 'damage-type:bludgeoning',
      parts: [part({}), { ...extra, selected: false, available: false }],
      partRolls: [],
    };
    const removeDamagePart = vi.fn(async () => ({
      encounter: encounter({ combatants: [goblin, toren] }),
      pending: waiting,
      cast: [],
    }));
    const { fixture, el } = await render(AttackOutcome.HIT, RollMode.NORMAL, { removeDamagePart });
    fixture.componentRef.setInput('options', options([applied]));
    await settle(fixture);
    const take = button(el, 'Tirar');
    take.focus();
    take.click();
    await settle(fixture);
    const field = el.querySelector<HTMLInputElement>('.ask__field')!;
    field.value = 'motivo';
    field.dispatchEvent(new Event('input'));
    await settle(fixture);
    field.focus();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await settle(fixture, 2);
    fixture.componentRef.setInput('options', options([waiting]));
    await settle(fixture, 2);
    const head = el.querySelector('app-npc-result .dmg__head');
    expect(head).not.toBeNull();
    expect(document.activeElement).toBe(head);
  });
});
