import { type ComponentFixture, TestBed } from '@angular/core/testing';

import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { fakeCombatClient } from '../../../../core/combat/combat-client-testing';
import type { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { HiddenReminder } from './hidden-reminder';

const plain = (t: string | null | undefined) => (t ?? '').replace(/\s+/g, ' ').trim();

const fight = (label: string, over: { hidden?: boolean; round?: number; turn?: string } = {}) =>
  encounter({
    round: over.round ?? 2,
    currentCombatantId: over.turn ?? 'g',
    combatants: [combatant({ id: 'g', label, hidden: over.hidden ?? true })],
  });

describe('HiddenReminder (#1916)', () => {
  const setHidden = vi.fn();
  const apply = vi.fn();

  beforeEach(() => {
    setHidden.mockReset();
    apply.mockReset();
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        {
          provide: CombatClient,
          useValue: fakeCombatClient({ setHidden }),
        },
      ],
    });
  });

  function draw(e: Encounter, master = true) {
    const fixture = TestBed.createComponent(HiddenReminder);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('attackerId', 'g');
    fixture.componentRef.setInput('master', master);
    fixture.componentRef.setInput('state', { apply } as unknown as CombatState);
    fixture.componentRef.setInput('encounter', e);
    fixture.detectChanges();
    return fixture;
  }

  const notice = (f: ComponentFixture<HiddenReminder>) =>
    (f.nativeElement as HTMLElement).querySelector<HTMLElement>(
      '.mr-notice--neutral:not([hidden])',
    );
  const button = (f: ComponentFixture<HiddenReminder>, name: string) =>
    Array.from((f.nativeElement as HTMLElement).querySelectorAll('button')).find((b) =>
      plain(b.textContent).includes(name),
    )!;

  it('says who is still hidden, with the two buttons, as a status that takes no focus', () => {
    const before = document.activeElement;
    const f = draw(fight('Goblin 2'));
    expect(notice(f)!.getAttribute('role')).toBe('status');
    expect(plain(notice(f)!.querySelector('p')!.textContent)).toBe(
      'Quem ataca revela onde está. O Goblin 2 continua escondido dos jogadores.',
    );
    expect(button(f, 'Revelar Goblin 2')).toBeTruthy();
    expect(button(f, 'Manter escondido')).toBeTruthy();
    expect(document.activeElement).toBe(before);
  });

  it('uses the article of the name', () => {
    const f = draw(fight('Aranha-lobo 1'));
    expect(plain(notice(f)!.textContent)).toContain(
      'A Aranha-lobo 1 continua escondida dos jogadores.',
    );
    expect(button(f, 'Manter escondida')).toBeTruthy();
  });

  it('is not for a player, nor for a creature that is not hidden', () => {
    expect(notice(draw(fight('Goblin 2'), false))).toBeNull();
    expect(notice(draw(fight('Goblin 2', { hidden: false })))).toBeNull();
  });

  it('reveals the attacker and goes when the combat says it is shown', async () => {
    const shown = fight('Goblin 2', { hidden: false });
    setHidden.mockResolvedValue(shown);
    const f = draw(fight('Goblin 2'));
    button(f, 'Revelar Goblin 2').click();
    await f.whenStable();
    expect(setHidden).toHaveBeenCalledWith('c', 'enc', 'g', false);
    expect(apply).toHaveBeenCalledWith(shown);
    f.componentRef.setInput('encounter', shown);
    f.detectChanges();
    expect(notice(f)).toBeNull();
  });

  it('says why the reveal failed, and stays', async () => {
    setHidden.mockRejectedValue(new Error('lost'));
    const f = draw(fight('Goblin 2'));
    button(f, 'Revelar Goblin 2').click();
    await f.whenStable();
    f.detectChanges();
    expect((f.nativeElement as HTMLElement).querySelector('[role="alert"]')).not.toBeNull();
    expect(notice(f)).not.toBeNull();
  });

  it('keeps hidden for the rest of the turn, also drawn again, and asks again at the next', () => {
    const f = draw(fight('Goblin 2'));
    button(f, 'Manter escondido').click();
    f.detectChanges();
    expect(notice(f)).toBeNull();
    expect(setHidden).not.toHaveBeenCalled();
    f.destroy();
    expect(notice(draw(fight('Goblin 2')))).toBeNull();
    expect(notice(draw(fight('Goblin 2', { round: 3 })))).not.toBeNull();
    expect(notice(draw(fight('Goblin 2', { turn: 't' })))).not.toBeNull();
  });

  it("moves the focus to the result's head when it goes while the focus is inside", async () => {
    const f = draw(fight('Goblin 2'));
    const host = f.nativeElement as HTMLElement;
    const parent = host.parentElement!;
    const result = document.createElement('app-attack-result');
    result.innerHTML = '<div class="part">Alvo</div>';
    parent.insertBefore(result, host);
    const keep = button(f, 'Manter escondido');
    keep.focus();
    keep.click();
    f.detectChanges();
    await f.whenStable();
    expect(document.activeElement).toBe(result.querySelector('.part'));
    result.remove();
  });
});
