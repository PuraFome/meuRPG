import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TabItem } from '../tab-list/tab-list';
import { RailPanel, SessionRail } from './session-rail';

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [SessionRail, RailPanel],
  template: `
    <app-session-rail label="Conversa" [tabs]="tabs()" [(selected)]="selected">
      <div appRailPanel="chat"><input class="draft" aria-label="Mensagem" /></div>
      <div appRailPanel="sheet">Ficha</div>
    </app-session-rail>
  `,
})
class Host {
  readonly tabs = signal<readonly TabItem[]>([
    { id: 'chat', label: 'Conversa', badge: '3', words: '3 mensagens novas' },
    { id: 'sheet', label: 'Ficha' },
  ]);
  readonly selected = signal('');
}

describe('SessionRail', () => {
  function setup() {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const panel = (id: string) =>
      el.querySelector<HTMLElement>(`[role="tabpanel"]#rail-panel-${id}`)!;
    const tab = (i: number) => el.querySelectorAll<HTMLButtonElement>('[role="tab"]')[i];
    return { fixture, el, panel, tab };
  }

  it('is an aside named by its user', () => {
    const { el } = setup();
    const aside = el.querySelector('app-session-rail')!;
    expect(aside.getAttribute('role')).toBe('complementary');
    expect(aside.getAttribute('aria-label')).toBe('Conversa');
  });

  it('has a tab list with the counts in words', () => {
    const { tab } = setup();
    expect(tab(0).getAttribute('aria-label')).toBe('Conversa 3, 3 mensagens novas');
    expect(tab(0).getAttribute('aria-selected')).toBe('true');
  });

  it('keeps every panel mounted and hides the inactive one, named by its tab', () => {
    const { fixture, panel, tab } = setup();
    expect(panel('chat').hidden).toBe(false);
    expect(panel('sheet').hidden).toBe(true);
    expect(panel('sheet').getAttribute('aria-labelledby')).toBe('rail-tab-sheet');
    tab(1).click();
    fixture.detectChanges();
    expect(panel('chat').hidden).toBe(true);
    expect(panel('sheet').hidden).toBe(false);
    expect(fixture.componentInstance.selected()).toBe('sheet');
  });

  it('keeps the draft of a hidden panel', () => {
    const { fixture, el, tab } = setup();
    const draft = el.querySelector<HTMLInputElement>('.draft')!;
    draft.value = 'meio escrito';
    tab(1).click();
    fixture.detectChanges();
    tab(0).click();
    fixture.detectChanges();
    expect(el.querySelector<HTMLInputElement>('.draft')?.value).toBe('meio escrito');
  });

  it('draws no tab list for a single tab', () => {
    const { fixture, el } = setup();
    fixture.componentInstance.tabs.set([{ id: 'chat', label: 'Conversa' }]);
    fixture.detectChanges();
    expect(el.querySelector('[role="tablist"]')).toBeNull();
    expect(el.querySelector('#rail-panel-chat')?.getAttribute('aria-labelledby')).toBeNull();
  });

  it('draws the tab list for a single tab when asked, and wires the panel to it', () => {
    @Component({
      changeDetection: ChangeDetectionStrategy.OnPush,
      imports: [SessionRail, RailPanel],
      template: `
        <app-session-rail label="Ações" [tabs]="tabs" [showSingle]="true">
          <div appRailPanel="actions">Reação</div>
        </app-session-rail>
      `,
    })
    class Single {
      readonly tabs: readonly TabItem[] = [{ id: 'actions', label: 'Ações' }];
    }
    const fixture = TestBed.createComponent(Single);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelectorAll('[role="tab"]')).toHaveLength(1);
    expect(el.querySelector('#rail-panel-actions')?.getAttribute('aria-labelledby')).toBe(
      'rail-tab-actions',
    );
  });

  it('leaves more room under itself while it starts lower than where it sticks', async () => {
    const { fixture, el } = setup();
    await fixture.whenStable();
    const rail = el.querySelector<HTMLElement>('app-session-rail')!;
    rail.style.top = '124px';
    const startsAt = (top: number) => {
      rail.getBoundingClientRect = () => ({ top }) as DOMRect;
      window.dispatchEvent(new Event('resize'));
      return rail.style.getPropertyValue('--mr-rail-tail');
    };
    expect(startsAt(300)).toBe('176px');
    // Stuck under the bars: the stylesheet's own room is enough.
    expect(startsAt(124)).toBe('');
  });
});
