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

  async function settle(f: ComponentFixture<HiddenReminder>) {
    await f.whenStable();
    f.detectChanges();
  }

  async function draw(e: Encounter, master = true) {
    const fixture = TestBed.createComponent(HiddenReminder);
    fixture.componentRef.setInput('campaignId', 'c');
    fixture.componentRef.setInput('attackerId', 'g');
    fixture.componentRef.setInput('master', master);
    fixture.componentRef.setInput('state', { apply } as unknown as CombatState);
    fixture.componentRef.setInput('encounter', e);
    fixture.detectChanges();
    await settle(fixture);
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

  it('says who is still hidden, with the two buttons, as a status that takes no focus', async () => {
    const before = document.activeElement;
    const f = await draw(fight('Goblin 2'));
    expect(notice(f)!.querySelector('[role="status"] p')).not.toBeNull();
    expect(notice(f)!.querySelector('[role="status"] button')).toBeNull();
    expect((f.nativeElement as HTMLElement).querySelectorAll('[role="status"]')).toHaveLength(1);
    expect(plain(notice(f)!.querySelector('p')!.textContent)).toBe(
      'Quem ataca revela onde está. O Goblin 2 continua escondido dos jogadores.',
    );
    expect(button(f, 'Revelar Goblin 2')).toBeTruthy();
    expect(button(f, 'Manter escondido')).toBeTruthy();
    expect(document.activeElement).toBe(before);
  });

  it('uses the article of the name', async () => {
    const f = await draw(fight('Aranha-lobo 1'));
    expect(plain(notice(f)!.textContent)).toContain(
      'A Aranha-lobo 1 continua escondida dos jogadores.',
    );
    expect(button(f, 'Manter escondida')).toBeTruthy();
  });

  it('is not for a player, nor for a creature that is not hidden', async () => {
    expect(notice(await draw(fight('Goblin 2'), false))).toBeNull();
    expect(notice(await draw(fight('Goblin 2', { hidden: false })))).toBeNull();
  });

  it('reveals the attacker and goes when the combat says it is shown', async () => {
    const shown = fight('Goblin 2', { hidden: false });
    setHidden.mockResolvedValue(shown);
    const f = await draw(fight('Goblin 2'));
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
    const f = await draw(fight('Goblin 2'));
    button(f, 'Revelar Goblin 2').click();
    await f.whenStable();
    f.detectChanges();
    expect((f.nativeElement as HTMLElement).querySelector('[role="alert"]')).not.toBeNull();
    expect(notice(f)).not.toBeNull();
  });

  it('keeps hidden for the rest of the turn, also drawn again, and asks again at the next', async () => {
    const f = await draw(fight('Goblin 2'));
    button(f, 'Manter escondido').click();
    f.detectChanges();
    expect(notice(f)).toBeNull();
    expect(setHidden).not.toHaveBeenCalled();
    f.destroy();
    expect(notice(await draw(fight('Goblin 2')))).toBeNull();
    expect(notice(await draw(fight('Goblin 2', { round: 3 })))).not.toBeNull();
    expect(notice(await draw(fight('Goblin 2', { turn: 't' })))).not.toBeNull();
  });

  it('has the live region in the page before its text', async () => {
    const f = await draw(fight('Goblin 2'), false);
    const region = (f.nativeElement as HTMLElement).querySelector('[role="status"]')!;
    expect(region).not.toBeNull();
    expect(plain(region.textContent)).toBe('');
    f.componentRef.setInput('master', true);
    f.detectChanges();
    await settle(f);
    expect((f.nativeElement as HTMLElement).querySelector('[role="status"]')).toBe(region);
    expect(plain(region.textContent)).toContain('continua escondido');
  });

  const alert = (f: ComponentFixture<HiddenReminder>) =>
    (f.nativeElement as HTMLElement).querySelector('[role="alert"]');

  async function failed() {
    setHidden.mockRejectedValue(new Error('lost'));
    const f = await draw(fight('Goblin 2'));
    button(f, 'Revelar Goblin 2').click();
    await settle(f);
    expect(alert(f)).not.toBeNull();
    return f;
  }

  it('drops the error with "Manter escondido"', async () => {
    const f = await failed();
    button(f, 'Manter escondido').click();
    f.detectChanges();
    expect(alert(f)).toBeNull();
  });

  it('drops the error with the turn, and when the creature is shown from elsewhere', async () => {
    const f = await failed();
    f.componentRef.setInput('encounter', fight('Goblin 2', { round: 3 }));
    f.detectChanges();
    expect(alert(f)).toBeNull();
    const g = await failed();
    g.componentRef.setInput('encounter', fight('Goblin 2', { hidden: false }));
    g.detectChanges();
    expect(alert(g)).toBeNull();
  });

  it('drops the error when it is tried again', async () => {
    const f = await failed();
    setHidden.mockReturnValue(new Promise(() => undefined));
    button(f, 'Revelar Goblin 2').click();
    f.detectChanges();
    expect(alert(f)).toBeNull();
  });

  it('stays kept while a member of the joint turn ends its part', async () => {
    const joint = (current: string) =>
      ({ ...fight('Goblin 2', { turn: current }), turnGroupIds: ['g', 'h'] }) as Encounter;
    const f = await draw(joint('h'));
    button(f, 'Manter escondido').click();
    f.detectChanges();
    f.componentRef.setInput('encounter', joint('g'));
    f.detectChanges();
    expect(notice(f)).toBeNull();
  });

  it('stays kept when a member of the joint turn falls and comes back, also drawn again', async () => {
    const joint = (group: string[]) => ({ ...fight('Goblin 2'), turnGroupIds: group }) as Encounter;
    const f = await draw(joint(['g', 'h']));
    button(f, 'Manter escondido').click();
    f.detectChanges();
    f.componentRef.setInput('encounter', joint(['g']));
    f.detectChanges();
    expect(notice(f)).toBeNull();
    f.destroy();
    expect(notice(await draw(joint(['g'])))).toBeNull();
    expect(notice(await draw(joint(['g', 'h'])))).toBeNull();
  });

  it('gives the focus to the card’s status line when that is the result’s head', async () => {
    const f = await draw(fight('Goblin 2'));
    const host = f.nativeElement as HTMLElement;
    const card = document.createElement('div');
    card.innerHTML =
      '<app-npc-result><p class="last">Arco curto em Toren: 9, errou.</p></app-npc-result>';
    document.body.append(card);
    card.append(host);
    button(f, 'Manter escondido').focus();
    button(f, 'Manter escondido').click();
    await settle(f);
    expect(document.activeElement).toBe(card.querySelector('.last'));
    card.remove();
  });

  function headBefore(f: ComponentFixture<HiddenReminder>) {
    const host = f.nativeElement as HTMLElement;
    const result = document.createElement('app-attack-result');
    result.innerHTML = '<div class="part">Alvo</div>';
    host.parentElement!.insertBefore(result, host);
    return result;
  }

  it('keeps the focus on "Revelar" while it runs, then takes it to the head of the result', async () => {
    let done!: (e: Encounter) => void;
    setHidden.mockReturnValue(new Promise<Encounter>((r) => (done = r)));
    const f = await draw(fight('Goblin 2'));
    const result = headBefore(f);
    const reveal = button(f, 'Revelar Goblin 2');
    reveal.focus();
    reveal.click();
    f.detectChanges();
    // A natively disabled button drops the focus in a browser.
    expect(reveal.disabled).toBe(false);
    expect(reveal.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(reveal);
    reveal.click();
    expect(setHidden).toHaveBeenCalledTimes(1);
    const shown = fight('Goblin 2', { hidden: false });
    done(shown);
    await settle(f);
    f.componentRef.setInput('encounter', shown);
    f.detectChanges();
    await settle(f);
    expect(document.activeElement).toBe(result.querySelector('.part'));
    result.remove();
  });

  it('keeps the focus on "Revelar" after a failure', async () => {
    let fail!: (e: Error) => void;
    setHidden.mockReturnValue(new Promise((_, r) => (fail = r)));
    const f = await draw(fight('Goblin 2'));
    const reveal = button(f, 'Revelar Goblin 2');
    reveal.focus();
    reveal.click();
    f.detectChanges();
    expect(reveal.disabled).toBe(false);
    fail(new Error('lost'));
    await settle(f);
    expect(document.activeElement).toBe(reveal);
  });

  it("moves the focus to the result's head when it goes while the focus is inside", async () => {
    const f = await draw(fight('Goblin 2'));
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
