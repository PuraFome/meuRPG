import { TestBed } from '@angular/core/testing';

import { NextTurn } from './next-turn';

describe('NextTurn', () => {
  function setup(pendingNote: string | null) {
    const fixture = TestBed.createComponent(NextTurn);
    fixture.componentRef.setInput('pendingNote', pendingNote);
    const sent: boolean[] = [];
    fixture.componentInstance.next.subscribe((discard) => sent.push(discard));
    fixture.detectChanges();
    return { fixture, el: fixture.nativeElement as HTMLElement, sent };
  }

  it('passes the turn at once when nothing is owed', () => {
    const { el, sent } = setup(null);
    el.querySelector<HTMLButtonElement>('.next')!.click();
    expect(sent).toEqual([false]);
  });

  it('is outlined while another panel (the opportunity offer) has the filled button, and filled again after', () => {
    const { fixture, el } = setup(null);
    const button = () => el.querySelector<HTMLButtonElement>('.next')!;
    expect(button().classList.contains('mat-mdc-unelevated-button')).toBe(true);
    fixture.componentRef.setInput('quiet', true);
    fixture.detectChanges();
    expect(button().classList.contains('mat-mdc-outlined-button')).toBe(true);
    fixture.componentRef.setInput('quiet', false);
    fixture.detectChanges();
    expect(button().classList.contains('mat-mdc-unelevated-button')).toBe(true);
  });

  it('asks in place when a damage is owed, "Voltar" keeps the turn and "Passar o turno" discards it', async () => {
    const { fixture, el, sent } = setup('Falta aplicar 5 de dano');
    el.querySelector<HTMLButtonElement>('.next')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(sent).toEqual([]);
    expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
      'Há dano sem aplicar. Passar o turno mesmo assim?',
    );
    const [back, go] = Array.from(el.querySelectorAll<HTMLButtonElement>('.ask__buttons button'));
    expect(back.textContent?.trim()).toBe('Voltar');
    back.click();
    fixture.detectChanges();
    expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    el.querySelector<HTMLButtonElement>('.next')!.click();
    fixture.detectChanges();
    el.querySelectorAll<HTMLButtonElement>('.ask__buttons button')[1].click();
    expect(sent).toEqual([true]);
    expect(go.textContent?.trim()).toBe('Passar o turno');
  });

  it('asks about the healing when only a healing is owed, and discards it on "Passar o turno"', async () => {
    const { fixture, el, sent } = setup('Falta rolar a cura');
    el.querySelector<HTMLButtonElement>('.next')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const ask = el.querySelector('[role="alertdialog"]')!;
    expect(ask.querySelector('.ask__title')?.textContent?.trim()).toBe(
      'Há cura sem rolar. Passar o turno mesmo assim?',
    );
    expect(ask.querySelector('.ask__text')?.textContent?.trim()).toBe(
      'A cura que ficou esperando é descartada.',
    );
    el.querySelectorAll<HTMLButtonElement>('.ask__buttons button')[1].click();
    expect(sent).toEqual([true]);
  });

  it('asks about the damage when one is still to roll, alone or with a healing', () => {
    const { fixture, el } = setup('Falta rolar o dano');
    el.querySelector<HTMLButtonElement>('.next')!.click();
    fixture.detectChanges();
    const ask = el.querySelector('[role="alertdialog"]')!;
    expect(ask.textContent).toContain('Há dano sem aplicar. Passar o turno mesmo assim?');
    expect(ask.textContent).toContain('O dano que ficou esperando é descartado.');
  });

  it('stays in its place, off, with the reason, in a joint turn; pressing it passes nothing', () => {
    const { fixture, el, sent } = setup(null);
    fixture.componentRef.setInput('joint', true);
    fixture.detectChanges();
    const button = el.querySelector<HTMLButtonElement>('.next')!;
    expect(button.textContent).toContain('Próximo turno');
    expect(button.classList.contains('next--off')).toBe(true);
    expect(button.getAttribute('aria-disabled')).toBe('true');
    expect(el.querySelector('.why')?.textContent).toContain(
      'Cada um encerra a parte no painel Turno',
    );
    button.click();
    expect(sent).toEqual([]);
  });

  it('asks the idle character without a pronoun, whoever the character is', () => {
    for (const name of ['Toren', 'Brisa', 'Seraphin']) {
      const { fixture, el } = setup(null);
      fixture.componentRef.setInput('idle', name);
      fixture.detectChanges();
      el.querySelector<HTMLButtonElement>('.next')!.click();
      fixture.detectChanges();
      expect(el.querySelector('#idle-title')?.textContent?.trim()).toBe(
        `Passar a vez de ${name}, que ainda não agiu?`,
      );
    }
  });

  describe('a player character who has not acted', () => {
    function idle() {
      const opened = setup(null);
      opened.fixture.componentRef.setInput('idle', 'Toren');
      opened.fixture.detectChanges();
      opened.el.querySelector<HTMLButtonElement>('.next')!.click();
      opened.fixture.detectChanges();
      return opened;
    }

    it('asks in place before passing; "Cancelar" keeps the turn, "Passar a vez" passes it', () => {
      const { fixture, el, sent } = idle();
      expect(sent).toEqual([]);
      expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
        'Passar a vez de Toren, que ainda não agiu?',
      );
      const [cancel, pass] = Array.from(
        el.querySelectorAll<HTMLButtonElement>('.ask__buttons button'),
      );
      expect(cancel.textContent?.trim()).toBe('Cancelar');
      cancel.click();
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
      el.querySelector<HTMLButtonElement>('.next')!.click();
      fixture.detectChanges();
      el.querySelectorAll<HTMLButtonElement>('.ask__buttons button')[1].click();
      expect(sent).toEqual([false]);
      expect(pass.textContent?.trim()).toBe('Passar a vez');
    });

    it('closes on Escape', () => {
      const { fixture, el, sent } = idle();
      el.querySelector('[role="alertdialog"]')!.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape' }),
      );
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
      expect(sent).toEqual([]);
    });
  });

  describe('the question about the owed damage', () => {
    function ask() {
      const opened = setup('Falta aplicar 5 de dano');
      opened.el.querySelector<HTMLButtonElement>('.next')!.click();
      opened.fixture.detectChanges();
      expect(opened.el.querySelector('[role="alertdialog"]')).not.toBeNull();
      return opened;
    }

    it('closes when the owed damage is gone (applied elsewhere)', () => {
      const { fixture, el } = ask();
      fixture.componentRef.setInput('pendingNote', null);
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    });

    it('does not discard once the owed damage is gone', () => {
      const { fixture, el, sent } = ask();
      fixture.componentRef.setInput('pendingNote', null);
      fixture.detectChanges();
      el.querySelector<HTMLButtonElement>('.ask__go')?.click();
      expect(sent).not.toContain(true);
    });

    it('closes when the turn moves on', () => {
      const { fixture, el } = ask();
      fixture.componentRef.setInput('turn', 'g2:1');
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    });
  });

  it('is off with the reason written under it and linked to it while a question holds the turn', () => {
    const fixture = TestBed.createComponent(NextTurn);
    fixture.componentRef.setInput('waiting', true);
    fixture.componentRef.setInput('why', 'Responda ao pedido abaixo para seguir.');
    const sent: boolean[] = [];
    fixture.componentInstance.next.subscribe((d) => sent.push(d));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const button = el.querySelector<HTMLButtonElement>('.next')!;
    const why = el.querySelector('.why')!;
    expect(why.textContent).toContain('Responda ao pedido abaixo para seguir.');
    expect(button.getAttribute('aria-describedby')).toBe(why.id);
    expect(button.getAttribute('aria-disabled')).toBe('true');
    button.click();
    expect(sent).toEqual([]);
  });

  it('says what legendary actions are left under the button, and nothing when none is', () => {
    const fixture = TestBed.createComponent(NextTurn);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('[data-testid="legendary-left"]')).toBeNull();
    fixture.componentRef.setInput('legendary', 'Restam 2 ações lendárias: Dragão vermelho adulto.');
    fixture.detectChanges();
    const line = el.querySelector('[data-testid="legendary-left"]');
    expect(line?.textContent).toContain('Restam 2 ações lendárias: Dragão vermelho adulto.');
    // Under the button, and the button still passes the turn.
    expect(line?.previousElementSibling?.classList.contains('next')).toBe(true);
  });

  describe('the master acts for a character with something still to make', () => {
    const label = 'Encerrar o turno de Pensantus';
    const beam = 'Ainda falta 1 raio de Rajada Mística.';
    const strikes = 'Ainda faltam 2 golpes de Rajada de Golpes.';
    const buttons = (el: HTMLElement) =>
      Array.from(el.querySelectorAll<HTMLButtonElement>('.ask__buttons button'));

    function acting(words: string, pendingNote: string | null = null) {
      const opened = setup(pendingNote);
      opened.fixture.componentRef.setInput('label', label);
      opened.fixture.componentRef.setInput('stillToMake', words);
      opened.fixture.detectChanges();
      return opened;
    }

    function press({ fixture, el }: ReturnType<typeof setup>) {
      el.querySelector<HTMLButtonElement>('.next')!.click();
      fixture.detectChanges();
    }

    it.each([beam, strikes])('asks "%s Encerrar mesmo?", on the safe "Voltar"', async (words) => {
      const opened = acting(words);
      const { fixture, el, sent } = opened;
      press(opened);
      await fixture.whenStable();
      expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
        `${words} Encerrar mesmo?`,
      );
      expect(buttons(el).map((b) => b.textContent?.trim())).toEqual(['Voltar', label]);
      expect(document.activeElement).toBe(buttons(el)[0]);
      expect(sent).toEqual([]);
      buttons(el)[0].click();
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
      press(opened);
      buttons(el)[1].click();
      expect(sent).toEqual([false]);
    });

    it('closes on Escape', () => {
      const opened = acting(beam);
      press(opened);
      opened.el
        .querySelector('[role="alertdialog"]')!
        .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
      opened.fixture.detectChanges();
      expect(opened.el.querySelector('[role="alertdialog"]')).toBeNull();
      expect(opened.sent).toEqual([]);
    });

    it('names what is left inside the question about the damage, one question only', () => {
      const opened = acting(beam, 'Falta aplicar 5 de dano');
      const { fixture, el, sent } = opened;
      press(opened);
      expect(el.querySelectorAll('[role="alertdialog"]')).toHaveLength(1);
      expect(el.querySelector('.ask__title')?.textContent).toContain(
        'Há dano sem aplicar. Passar o turno mesmo assim?',
      );
      const text = el.querySelector('.ask__text')?.textContent;
      expect(text).toContain('O dano que ficou esperando é descartado.');
      expect(text).toContain(beam);
      expect(el.textContent).not.toContain('Encerrar mesmo?');
      buttons(el)[1].click();
      fixture.detectChanges();
      expect(sent).toEqual([true]);
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    });

    it('has the damage question described by its text, with what is left', () => {
      const opened = acting(beam, 'Falta aplicar 5 de dano');
      press(opened);
      const ask = opened.el.querySelector('[role="alertdialog"]')!;
      const id = ask.getAttribute('aria-describedby');
      expect(id).toBeTruthy();
      expect(opened.el.querySelector(`[id="${id}"]`)?.textContent).toContain(beam);
    });

    it('closes when the words change', () => {
      const opened = acting(strikes);
      press(opened);
      opened.fixture.componentRef.setInput(
        'stillToMake',
        'Ainda falta 1 golpe de Rajada de Golpes.',
      );
      opened.fixture.detectChanges();
      expect(opened.el.querySelector('[role="alertdialog"]')).toBeNull();
    });

    it('does not decide on old options: a tap waits for them, then asks', () => {
      const opened = acting('');
      const { fixture, el, sent } = opened;
      fixture.componentRef.setInput('settling', true);
      fixture.detectChanges();
      press(opened);
      expect(sent).toEqual([]);
      expect(el.querySelector('.next')!.getAttribute('aria-busy')).toBe('true');
      fixture.componentRef.setInput('stillToMake', beam);
      fixture.componentRef.setInput('settling', false);
      fixture.detectChanges();
      expect(el.querySelector('[role="alertdialog"]')?.textContent).toContain(
        `${beam} Encerrar mesmo?`,
      );
      expect(sent).toEqual([]);
    });

    it('ends the turn once the fresh options leave nothing to make', () => {
      const opened = acting(beam);
      const { fixture, sent } = opened;
      fixture.componentRef.setInput('settling', true);
      fixture.detectChanges();
      press(opened);
      fixture.componentRef.setInput('stillToMake', '');
      fixture.componentRef.setInput('settling', false);
      fixture.detectChanges();
      expect(sent).toEqual([false]);
    });

    it.each([
      ['turn', 'g:1'],
      ['label', 'Próximo turno'],
    ])('forgets the waiting tap when the %s changes', (input, value) => {
      const opened = acting('');
      const { fixture, el, sent } = opened;
      fixture.componentRef.setInput('settling', true);
      fixture.detectChanges();
      press(opened);
      fixture.componentRef.setInput(input, value);
      fixture.componentRef.setInput('settling', false);
      fixture.detectChanges();
      expect(sent).toEqual([]);
      expect(el.querySelector('[role="alertdialog"]')).toBeNull();
    });
  });
});
