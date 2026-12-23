import { TestBed } from '@angular/core/testing';

import { ChoiceCards } from './choice-cards';

const card = (id: string) => ({ id, title: id, detail: '', enabled: true, reason: '' });

describe('ChoiceCards: past the number of the slot', () => {
  it('says it under the cards, tied to the group, and only when there is something to say', () => {
    const fixture = TestBed.createComponent(ChoiceCards);
    fixture.componentRef.setInput('rows', [card('a'), card('b')]);
    fixture.componentRef.setInput('mode', 'check');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const group = el.querySelector('.rows') as HTMLElement;
    expect(group.getAttribute('aria-describedby')).toBeNull();

    fixture.componentRef.setInput('over', 'Alvos demais para este espaço: no máximo 1');
    fixture.detectChanges();
    const line = el.querySelector('app-over-limit') as HTMLElement;
    expect(line.querySelector('[role="status"]')?.textContent).toContain('no máximo 1');
    expect(group.getAttribute('aria-describedby')).toBe(line.id);
  });
});
