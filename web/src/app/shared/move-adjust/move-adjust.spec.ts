import { TestBed } from '@angular/core/testing';

import { MoveAdjust } from './move-adjust';

describe('MoveAdjust', () => {
  function mount(inputs: Record<string, unknown> = {}) {
    const fixture = TestBed.createComponent(MoveAdjust);
    for (const [k, v] of Object.entries(inputs)) {
      fixture.componentRef.setInput(k, v);
    }
    const nudges: string[] = [];
    fixture.componentInstance.nudge.subscribe((key) => nudges.push(key));
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    return { fixture, el, nudges, buttons: Array.from(el.querySelectorAll('button')) };
  }

  it('says which way each arrow goes', () => {
    const { buttons, nudges } = mount();
    buttons.forEach((b) => b.click());
    expect(nudges).toEqual(['ArrowLeft', 'ArrowUp', 'ArrowDown', 'ArrowRight']);
    expect(buttons.every((b) => !b.hasAttribute('aria-disabled'))).toBe(true);
  });

  it('turns the four arrows off while disabled, and keeps the focus where it was', () => {
    const { fixture, buttons, nudges } = mount();
    buttons[1].focus();
    fixture.componentRef.setInput('disabled', true);
    fixture.detectChanges();
    buttons.forEach((b) => b.click());
    expect(nudges).toEqual([]);
    expect(buttons.map((b) => b.getAttribute('aria-disabled'))).toEqual(Array(4).fill('true'));
    expect(document.activeElement).toBe(buttons[1]);
  });

  it('names each group by its own caption', () => {
    const ids = [mount(), mount()].map(({ el }) => {
      const group = el.querySelector('[role="group"]')!;
      const id = group.getAttribute('aria-labelledby')!;
      expect(el.querySelector(`#${id}`)?.textContent).toContain('Ajustar a escolha');
      return id;
    });
    expect(ids[0]).not.toBe(ids[1]);
  });
});
