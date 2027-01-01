import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import type { WaitingQuestion } from '../../../core/combat/waiting-question';
import { settle } from '../../../../test-settle';
import { WaitingStrip } from './waiting-strip';

const shield: WaitingQuestion = {
  icon: 'shield',
  title: 'Você foi atingido',
  line: 'Usar Escudo Arcano?',
};

describe('WaitingStrip', () => {
  const question = signal<WaitingQuestion | null>(null);

  async function render() {
    question.set(null);
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(WaitingStrip);
    fixture.componentRef.setInput('campaignId', 'camp-1');
    fixture.componentRef.setInput('question', null);
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const say = async (q: WaitingQuestion | null) => {
      fixture.componentRef.setInput('question', q);
      await settle(fixture);
    };
    return { fixture, el, say };
  }

  it('is a status region that is empty when nothing waits', async () => {
    const { el } = await render();
    expect(el.getAttribute('role')).toBe('status');
    expect(el.textContent).toBe('');
    expect(el.children.length).toBe(0);
  });

  it('says the question and links to the live session, and empties again', async () => {
    const { el, say } = await render();
    await say(shield);
    expect(el.querySelector('.mr-notice--warning')).not.toBeNull();
    expect(el.textContent).toContain('Você foi atingido');
    expect(el.textContent).toContain('Usar Escudo Arcano?');
    const link = el.querySelector('a')!;
    expect(link.textContent?.trim()).toBe('Responder');
    expect(link.getAttribute('href')).toBe('/campaigns/camp-1/session');
    await say(null);
    expect(el.children.length).toBe(0);
  });

  it('does not move the focus', async () => {
    const { say } = await render();
    const before = document.activeElement;
    await say(shield);
    expect(document.activeElement).toBe(before);
  });

  describe('where the browser does not anchor the scroll', () => {
    async function scrolled(anchors: boolean) {
      vi.stubGlobal('CSS', { supports: () => anchors });
      const by = vi.fn();
      vi.stubGlobal('scrollBy', by);
      vi.stubGlobal('scrollY', 600);
      const t = await render();
      Object.defineProperty(t.el, 'offsetHeight', {
        get: () => (t.el.children.length ? 62 : 0),
      });
      return { ...t, by };
    }
    afterEach(() => vi.unstubAllGlobals());

    it('keeps the line being read in its place as the strip comes and goes', async () => {
      const { say, by } = await scrolled(false);
      await say(shield);
      expect(by).toHaveBeenLastCalledWith(0, 62);
      await say(null);
      expect(by).toHaveBeenLastCalledWith(0, -62);
    });

    it('leaves the scroll to the browser that anchors it', async () => {
      const { say, by } = await scrolled(true);
      await say(shield);
      expect(by).not.toHaveBeenCalled();
    });
  });
});
