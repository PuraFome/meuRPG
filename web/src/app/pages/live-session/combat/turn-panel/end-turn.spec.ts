import { TestBed } from '@angular/core/testing';

import { EndPart } from '../joint-turn/end-part';
import { EndTurn } from './end-turn';

describe('EndTurn', () => {
  function setup(own: { actionUsed: boolean; bonusActionUsed: boolean; conditions?: string[] }) {
    const fixture = TestBed.createComponent(EndTurn);
    fixture.componentRef.setInput('own', own);
    const ended: number[] = [];
    fixture.componentInstance.endTurn.subscribe(() => ended.push(1));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return { fixture, el, ended, end: () => el.querySelector<HTMLButtonElement>('.end')! };
  }

  it('is an outline while the action or the bonus action is still available (timeline.md, decision 2)', () => {
    expect(setup({ actionUsed: false, bonusActionUsed: false }).end().classList).not.toContain(
      'end--filled',
    );
    expect(setup({ actionUsed: true, bonusActionUsed: false }).end().classList).not.toContain(
      'end--filled',
    );
  });

  it('ends the turn at once, without asking, when a condition leaves no action to use', () => {
    const { fixture, el, ended, end } = setup({
      actionUsed: false,
      bonusActionUsed: false,
      conditions: ['condition:paralyzed'],
    });
    expect(end().classList).toContain('end--filled');
    end().click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    expect(ended).toEqual([1]);
  });

  it('ignores the attacks the server still counts when a condition leaves no action to use', () => {
    const { fixture, el, ended, end } = setup({
      actionUsed: false,
      bonusActionUsed: false,
      conditions: ['condition:paralyzed'],
    });
    fixture.componentRef.setInput('attacksLeft', 1);
    fixture.detectChanges();
    expect(end().classList).toContain('end--filled');
    end().click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    expect(ended).toEqual([1]);
  });

  it('asks in place, with the button’s own words, when no options were read and the action is used', () => {
    const { fixture, el, ended, end } = setup({ actionUsed: true, bonusActionUsed: true });
    fixture.componentRef.setInput('unread', true);
    fixture.detectChanges();
    end().click();
    fixture.detectChanges();
    expect(ended).toEqual([]);
    expect(el.querySelector('#end-ask')?.textContent?.trim()).toBe('Encerrar turno?');
  });

  it('is the filled button once both are used', () => {
    expect(setup({ actionUsed: true, bonusActionUsed: true }).end().classList).toContain(
      'end--filled',
    );
  });

  it('asks in place with the action unused, the focus on "Voltar", and ends only when confirmed', async () => {
    const { fixture, el, ended, end } = setup({ actionUsed: false, bonusActionUsed: false });
    end().click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(ended).toEqual([]);
    expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
      'Ainda tem ação disponível. Encerrar mesmo?',
    );
    const [back, go] = Array.from(el.querySelectorAll<HTMLButtonElement>('.ask__btn'));
    expect(back.textContent?.trim()).toBe('Voltar');
    back.click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    end().click();
    fixture.detectChanges();
    el.querySelectorAll<HTMLButtonElement>('.ask__btn')[1].click();
    expect(ended).toEqual([1]);
    expect(go.textContent?.trim()).toBe('Encerrar turno');
  });

  it('ends at once when the action is used', () => {
    const { end, ended } = setup({ actionUsed: true, bonusActionUsed: false });
    end().click();
    expect(ended).toEqual([1]);
  });

  it('while a reaction is awaited it stays reachable, dashed, with the reason read with it', () => {
    const { fixture, el, ended, end } = setup({ actionUsed: true, bonusActionUsed: true });
    fixture.componentRef.setInput('hold', {
      kind: 'other',
      lead: 'Esperando a reação de Brisa:',
      rest: ' a vez continua quando responderem.',
      damage: null,
      verb: '',
    });
    fixture.detectChanges();
    expect(end().getAttribute('aria-disabled')).toBe('true');
    expect(end().classList).toContain('end--off');
    expect(end().tabIndex).toBeGreaterThanOrEqual(0);
    const why = el.querySelector(`#${end().getAttribute('aria-describedby')}`);
    expect(why?.textContent?.trim()).toBe(
      'hourglass_topEsperando a reação de Brisa: a vez continua quando responderem.',
    );
    end().click();
    expect(ended).toEqual([]);
  });

  it("says the master's wait by the button, with the id the held rows point to", () => {
    const { fixture, el, ended, end } = setup({ actionUsed: true, bonusActionUsed: true });
    fixture.componentRef.setInput('hold', {
      kind: 'master',
      lead: 'Esperando o mestre.',
      rest: '',
      damage: null,
      verb: '',
    });
    fixture.detectChanges();
    expect(end().getAttribute('aria-disabled')).toBe('true');
    expect(end().getAttribute('aria-describedby')).toBe('master-wait-note');
    expect(el.querySelector('#master-wait-note')?.textContent).toContain('Esperando o mestre.');
    end().click();
    expect(ended).toEqual([]);
  });

  it('passes the turn of a surprised character at once, with nothing to ask (W7-X)', () => {
    const { fixture, el, ended, end } = setup({ actionUsed: false, bonusActionUsed: false });
    fixture.componentRef.setInput('surprised', true);
    fixture.componentRef.setInput('label', 'Passar o turno');
    fixture.detectChanges();
    expect(end().classList).toContain('end--filled');
    expect(end().textContent?.trim()).toContain('Passar o turno');
    end().click();
    expect(ended).toEqual([1]);
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
  });
  it('a tap while the options settle waits for them, then ends the turn on the fresh economy', async () => {
    // The action was just spent: the encounter says so, the options read before it still count an attack.
    const { fixture, el, ended, end } = setup({ actionUsed: true, bonusActionUsed: false });
    fixture.componentRef.setInput('attacksLeft', 1);
    fixture.componentRef.setInput('settling', true);
    fixture.detectChanges();
    end().click();
    fixture.detectChanges();
    expect(ended).toEqual([]);
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    expect(end().getAttribute('aria-busy')).toBe('true');
    fixture.componentRef.setInput('attacksLeft', 0);
    fixture.componentRef.setInput('settling', false);
    fixture.detectChanges();
    await fixture.whenStable();
    expect(ended).toEqual([1]);
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
  });

  it('a tap while the options settle still asks when the fresh economy has the action unused', async () => {
    const { fixture, el, ended, end } = setup({ actionUsed: false, bonusActionUsed: false });
    fixture.componentRef.setInput('settling', true);
    fixture.detectChanges();
    end().click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    fixture.componentRef.setInput('settling', false);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(ended).toEqual([]);
    expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
      'Ainda tem ação disponível. Encerrar mesmo?',
    );
  });

  it('asks about what is still to make even with the action used, and is not filled', () => {
    const { fixture, el, ended, end } = setup({ actionUsed: true, bonusActionUsed: true });
    fixture.componentRef.setInput('stillToMake', 'Ainda faltam 2 raios de Rajada Mística.');
    fixture.detectChanges();
    expect(end().classList).not.toContain('end--filled');
    end().click();
    fixture.detectChanges();
    expect(ended).toEqual([]);
    expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
      'Ainda faltam 2 raios de Rajada Mística. Encerrar mesmo?',
    );
    el.querySelectorAll<HTMLButtonElement>('.ask__btn')[1].click();
    expect(ended).toEqual([1]);
  });

  it('says what is still to make before the words about attacks and about the action', () => {
    const { fixture, el, end } = setup({ actionUsed: false, bonusActionUsed: false });
    fixture.componentRef.setInput('attacksLeft', 1);
    fixture.componentRef.setInput('stillToMake', 'Ainda faltam 2 raios de Rajada Mística.');
    fixture.detectChanges();
    end().click();
    fixture.detectChanges();
    expect(el.querySelector('.ask__text')?.textContent?.trim()).toBe(
      'Ainda faltam 2 raios de Rajada Mística. Encerrar mesmo?',
    );
  });

  it('does not ask a surprised or incapacitated one about what is still to make', () => {
    const surprised = setup({ actionUsed: true, bonusActionUsed: false });
    surprised.fixture.componentRef.setInput('surprised', true);
    const out = setup({
      actionUsed: true,
      bonusActionUsed: false,
      conditions: ['condition:paralyzed'],
    });
    for (const t of [surprised, out]) {
      t.fixture.componentRef.setInput('stillToMake', 'Ainda faltam 2 raios de Rajada Mística.');
      t.fixture.detectChanges();
      t.end().click();
      expect(t.ended).toEqual([1]);
    }
  });

  it('a tap while the options settle waits for them, then asks about the fresh beams', async () => {
    const { fixture, el, end } = setup({ actionUsed: true, bonusActionUsed: false });
    fixture.componentRef.setInput('settling', true);
    fixture.detectChanges();
    end().click();
    fixture.componentRef.setInput('stillToMake', 'Ainda faltam 2 raios de Rajada Mística.');
    fixture.componentRef.setInput('settling', false);
    fixture.detectChanges();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
      'Ainda faltam 2 raios de Rajada Mística. Encerrar mesmo?',
    );
  });

  const held = { lead: 'Falta rolar o dano:', rest: '', owed: null, master: false, button: true };

  it('closes its question for good when something comes to hold the turn', () => {
    const { fixture, el, end } = setup({ actionUsed: false, bonusActionUsed: false });
    end().click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')).not.toBeNull();
    for (const hold of [held, null]) {
      fixture.componentRef.setInput('hold', hold);
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    }
  });

  it('as the button of a part does', () => {
    const fixture = TestBed.createComponent(EndPart);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    el.querySelector<HTMLButtonElement>('button')!.click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')).not.toBeNull();
    for (const hold of [held, null]) {
      fixture.componentRef.setInput('hold', hold);
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    }
  });
});
