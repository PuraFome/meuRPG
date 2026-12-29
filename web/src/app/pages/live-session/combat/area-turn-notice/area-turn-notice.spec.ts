// Where the focus goes after "Entendi" (#1977). jsdom lays nothing out, so each test says what is in view.
import { onTestFinished, vi } from 'vitest';

import { focusOpenTab } from './area-turn-notice';

function page(html: string, inView: string) {
  const root = document.createElement('div');
  root.innerHTML = html;
  document.body.appendChild(root);
  const seen = root.querySelectorAll(inView);
  const at = new Map<number, Element>();
  root.querySelectorAll<HTMLElement>('*').forEach((el, i) => {
    el.getBoundingClientRect = () => new DOMRect(0, i * 10, 10, 10);
    if ([...seen].includes(el)) {
      at.set(i * 10 + 5, el);
    }
  });
  const had = Object.getOwnPropertyDescriptor(document, 'elementFromPoint');
  document.elementFromPoint = (_x, y) => at.get(y) ?? document.body;
  const focus = vi.spyOn(HTMLElement.prototype, 'focus');
  onTestFinished(() => {
    focus.mockRestore();
    if (had) {
      Object.defineProperty(document, 'elementFromPoint', had);
    } else {
      Reflect.deleteProperty(document, 'elementFromPoint');
    }
    root.remove();
  });
  focusOpenTab(root);
  return {
    focused: () => document.activeElement?.id,
    calls: () => focus.mock.calls.map((c) => c[0]),
  };
}

const PHONE = `<div class="phone"><div class="phone__panel" id="panel">
  <button id="above">Acima</button>
  <button id="off" aria-disabled="true">Indisponível</button>
  <button id="seen">Na tela</button>
</div></div>`;

const CHAT = `<div class="tri__rail"><div class="rail__panel tri__chat" id="panel">
  <button id="older">Carregar anteriores</button>
  <textarea id="box"></textarea>
</div></div>`;

describe('the focus after "Entendi" (#1977)', () => {
  it('goes to the first enabled control that is in view, scrolling nothing', () => {
    const p = page(PHONE, '#off, #seen');
    expect(p.focused()).toBe('seen');
    expect(p.calls()).toEqual([{ preventScroll: true }]);
  });

  it('goes to the message box in the conversation, not to a button of the lines', () => {
    const p = page(CHAT, '#older, #box');
    expect(p.focused()).toBe('box');
    expect(p.calls()).toEqual([{ preventScroll: true }]);
  });

  it('goes to the panel itself when no control is in view', () => {
    const p = page(PHONE, 'nothing');
    expect(p.focused()).toBe('panel');
    expect(p.calls()).toEqual([{ preventScroll: true }]);
  });

  it('goes to the conversation itself when the message box is out of view', () => {
    const p = page(CHAT, '#older');
    expect(p.focused()).toBe('panel');
    expect(p.calls()).toEqual([{ preventScroll: true }]);
  });
});
