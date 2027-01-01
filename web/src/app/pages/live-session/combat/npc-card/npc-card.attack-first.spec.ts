import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { AttackOutcome, PendingDamageStatus } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { settle } from '../../../../../test-settle';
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

async function render(outcome: AttackOutcome, mode = RollMode.NORMAL) {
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
      { provide: CombatClient, useValue: fakeCombatClient({ rollAttack, applyDamage }) },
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
