import { type ComponentFixture, TestBed } from '@angular/core/testing';

import { ChoiceRow } from './choice-row';

const choices = [
  { value: 'a', label: 'Um' },
  { value: 'b', label: 'Dois' },
  { value: 'c', label: 'Três' },
];

function render(over: Record<string, unknown> = {}) {
  TestBed.resetTestingModule();
  const fixture: ComponentFixture<ChoiceRow<string>> = TestBed.createComponent(ChoiceRow<string>);
  const inputs = { label: 'Escolha', choices, value: 'a', ...over };
  for (const [name, value] of Object.entries(inputs)) {
    fixture.componentRef.setInput(name, value);
  }
  const picked: string[] = [];
  fixture.componentInstance.valueChange.subscribe((v) => picked.push(v));
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const radios = () => Array.from(el.querySelectorAll<HTMLButtonElement>('[role="radio"]'));
  const group = () => el.querySelector('[role="radiogroup"]')!;
  const key = (k: string) =>
    group().dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
  return { fixture, el, radios, group, key, picked };
}

describe('ChoiceRow', () => {
  it('is a named radio group of chips, the chosen one checked and the tab stop', () => {
    const t = render();
    expect(t.group().getAttribute('aria-label')).toBe('Escolha');
    expect(t.radios().map((r) => r.textContent?.replace('check', '').trim())).toEqual([
      'Um',
      'Dois',
      'Três',
    ]);
    expect(t.radios().map((r) => r.getAttribute('aria-checked'))).toEqual([
      'true',
      'false',
      'false',
    ]);
    expect(t.radios().map((r) => r.tabIndex)).toEqual([0, -1, -1]);
    expect(t.group().classList).not.toContain('row--strip');
    expect(t.group().classList).not.toContain('row--fit');
  });

  it('draws a strip, and names what describes it', () => {
    const t = render({ variant: 'strip', describedBy: 'line' });
    expect(t.group().classList).toContain('row--strip');
    expect(t.group().getAttribute('aria-describedby')).toBe('line');
  });

  it('picks with a click and with the arrows, which wrap', () => {
    const t = render();
    t.radios()[1].click();
    t.key('ArrowLeft');
    t.key('ArrowDown');
    expect(t.picked).toEqual(['b', 'c', 'b']);
  });

  it('answers nothing while disabled', () => {
    const t = render({ disabled: true });
    t.radios()[1].click();
    t.key('ArrowRight');
    expect(t.picked).toEqual([]);
  });

  it('lets a chip be as wide as its words when it is told to fit', () => {
    expect(render({ variant: 'strip', fit: true }).group().classList).toContain('row--fit');
  });
});
