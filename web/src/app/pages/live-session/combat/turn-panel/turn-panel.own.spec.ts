import { TestBed } from '@angular/core/testing';

import { CombatantKind, CombatantState } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { TurnPanel } from './turn-panel';

/** The player's own numbers in the turn card on a phone, and what a hit does to them (#1920). */
describe('TurnPanel: the own numbers and a hit', () => {
  const text = 'O Goblin 1 acertou você: 5 de dano cortante.';
  const plain = (e: Element | null) => (e?.textContent ?? '').replace(/\s+/g, ' ').trim();

  // A phone: from 1024px the own turn is the bar.
  beforeEach(() => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: false,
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
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return { el, block: () => el.querySelector('app-own-numbers.block') };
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
    expect(plain(line)).not.toContain('CA 12');
  });

  it('keeps the block for a character that is down on its own turn', () => {
    const { block } = setup('pen', false, { state: CombatantState.DOWN });
    expect(plain(block())).toContain('CA 12');
  });
});
