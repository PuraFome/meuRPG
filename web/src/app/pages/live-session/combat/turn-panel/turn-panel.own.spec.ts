import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { CombatantKind, CombatantState } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import type { SaidElsewhere } from '../../../../core/combat/hit-news';
import { TurnPanel } from './turn-panel';

/** The player's own numbers in the turn card on a phone, and what a hit does to them (#1920). */
describe('TurnPanel: the own numbers and a hit', () => {
  const text = 'O Goblin 1 acertou você: 5 de dano cortante.';
  const plain = (e: Element | null) => (e?.textContent ?? '').replace(/\s+/g, ' ').trim();

  // A phone: from 1024px the own turn is the bar.
  let desktop = false;
  beforeEach(() => {
    desktop = false;
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: desktop && query === '(min-width: 1024px)',
      media: query,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
  });
  afterEach(() => vi.unstubAllGlobals());

  function setup(current: string, hit = false, over: Record<string, unknown> = {}) {
    const fixture = TestBed.createComponent(TurnPanel);
    const me = combatant({
      id: 'pen',
      label: 'Pensantus',
      kind: CombatantKind.PLAYER,
      mine: true,
      ...over,
    });
    fixture.componentRef.setInput(
      'encounter',
      encounter({
        combatants: [me, combatant({ id: 'g', label: 'Goblin 1' })],
        currentCombatantId: current,
      }),
    );
    fixture.componentRef.setInput('armorClass', 12);
    fixture.componentRef.setInput('hitPoints', { current: 19, max: 24, temporary: 8 });
    fixture.componentRef.setInput('hurt', hit ? { id: '1', text } : null);
    const said = signal<SaidElsewhere>(false);
    fixture.componentRef.setInput('numbersSaid', said);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return { fixture, said, el, block: () => el.querySelector('app-own-numbers.block') };
  }

  it('gives the card off the turn a block, in a live region, with the numbers', () => {
    const { block } = setup('g');
    expect(block()?.getAttribute('role')).toBe('status');
    expect(plain(block())).toContain('PV 19 de 24');
    expect(plain(block())).toContain('+8 temporários');
    expect(plain(block())).toContain('CA 12');
  });

  it('puts the hit where the armor class and the slots stand', () => {
    const { block } = setup('g', true);
    expect(plain(block())).toContain('PV 19 de 24');
    expect(plain(block())).toContain(text);
    expect(plain(block())).not.toContain('CA 12');
  });

  it('has no block on the own turn: the line of numbers says the hit', () => {
    const { el, block } = setup('pen', true);
    expect(block()).toBeNull();
    const line = el.querySelector('app-own-numbers')!;
    expect(line.getAttribute('role')).toBe('status');
    expect(plain(line)).toContain('PV 19 de 24');
    expect(plain(line)).toContain(text);
  });

  it('keeps the calm numbers laid out under the hit on the own turn, so the height stays', () => {
    const { fixture, el } = setup('pen', true);
    fixture.componentRef.setInput('slots', {
      usage: [{ level: 1, total: 4, used: 0 }],
      pact: null,
    });
    fixture.detectChanges();
    const line = el.querySelector('app-own-numbers')!;
    expect(plain(line)).toContain('CA 12');
    expect(plain(line)).toContain('+8 temporários');
    expect(line.querySelector('[role=group]')).not.toBeNull();
  });

  it('keeps the block for a character that is down on its own turn', () => {
    const { block } = setup('pen', false, { state: CombatantState.DOWN });
    expect(plain(block())).toContain('CA 12');
  });

  it('reads only what changed, so the line is not news again when the hit leaves', () => {
    const { block } = setup('g');
    expect(block()?.getAttribute('aria-atomic')).toBe('false');
  });

  it('tells who says the numbers: the card, or from 1024px the bar of the own turn', () => {
    expect(setup('g').said()).toBe('card');
    expect(setup('pen').said()).toBe('card');
    desktop = true;
    TestBed.resetTestingModule();
    expect(setup('g').said()).toBe('card');
    const own = setup('pen');
    expect(own.said()).toBe('bar');
    expect(own.el.querySelector('app-own-numbers')).toBeNull();
    own.fixture.destroy();
    expect(own.said()).toBe(false);
  });

  it('says a correction once, in the block and on the bar', () => {
    const sentence = 'O mestre ajustou os seus PV.';
    for (const turn of ['g', 'pen']) {
      desktop = turn === 'pen';
      TestBed.resetTestingModule();
      const { fixture, el } = setup(turn);
      fixture.componentRef.setInput('hurt', 'correction');
      fixture.detectChanges();
      const statuses = [...el.querySelectorAll('[role=status]')];
      expect(statuses.filter((s) => plain(s).includes(sentence))).toHaveLength(1);
    }
  });
});
