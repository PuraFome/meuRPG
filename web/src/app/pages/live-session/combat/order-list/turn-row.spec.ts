import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { vi } from 'vitest';

import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { OrderList } from './order-list';

// The row of the turn (#1906): the list follows the turn by its own scroll, and the turn's row stays at the edge it would
// leave by. jsdom has no layout, so the geometry is made up: a list 200 px tall of rows of 60 px, and the page's own
// bars are drawn with their boxes.

const ROW = 60;
const VIEW = 200;

const box = (top: number, height: number) =>
  ({ top, bottom: top + height, height, left: 0, right: 300, width: 300 }) as DOMRect;

interface Move {
  top: number;
  behavior?: string;
}

const scrolls = new Map<Element, number>();
const moves: Move[] = [];
const restore: (() => void)[] = [];
let pageMoves = 0;

const scroller = (e: Element) => e.matches('.order__scroll, .strip__list');
const rowsOf = (e: Element) => Array.from(e.querySelectorAll('li.row, .strip__list > li'));

function stub(target: object, name: string, value: PropertyDescriptor): void {
  const old = Object.getOwnPropertyDescriptor(target, name);
  Object.defineProperty(target, name, { configurable: true, ...value });
  restore.push(() => {
    if (old) {
      Object.defineProperty(target, name, old);
    } else {
      delete (target as Record<string, unknown>)[name];
    }
  });
}

function fakeLayout(): void {
  stub(Element.prototype, 'getBoundingClientRect', {
    value(this: Element) {
      if (scroller(this)) {
        return box(0, VIEW);
      }
      if (this.matches('.rail, .tri__area')) {
        return box(100, this.matches('.rail') ? 300 : 50);
      }
      if (this.matches('.app-bar')) {
        return box(0, 64);
      }
      if (this.matches('.phone__bar')) {
        return box(500, 80);
      }
      const list = this.closest('.order__scroll, .strip__list');
      if (!list || !this.matches('li')) {
        return box(0, 0);
      }
      const row = this.matches('li.row, .strip__list > li') ? this : this.querySelector('li.row');
      const page = (list as HTMLElement).style.overflowY === 'visible';
      const rail = list.closest('.rail');
      const moved = page
        ? rail
          ? (scrolls.get(rail) ?? 0)
          : window.scrollY
        : (scrolls.get(list) ?? 0);
      const height = ROW * Math.max(1, rowsOf(this).length);
      return box(rowsOf(list).indexOf(row!) * ROW - moved, height);
    },
  });
  stub(HTMLElement.prototype, 'offsetHeight', {
    get(this: HTMLElement) {
      return this.getBoundingClientRect().height;
    },
  });
  stub(Element.prototype, 'clientHeight', {
    get(this: Element) {
      return scroller(this) ? VIEW : 0;
    },
  });
  stub(Element.prototype, 'scrollHeight', {
    get(this: Element) {
      return scroller(this) ? rowsOf(this).length * ROW : 0;
    },
  });
  stub(Element.prototype, 'scrollTop', {
    get(this: Element) {
      return scrolls.get(this) ?? 0;
    },
    set(this: Element, v: number) {
      scrolls.set(this, v);
    },
  });
  stub(Element.prototype, 'scrollTo', {
    value(this: Element, to: Move) {
      moves.push(to);
      scrolls.set(this, to.top);
    },
  });
  stub(Element.prototype, 'scrollIntoView', { value: () => pageMoves++ });
}

const names = Array.from({ length: 12 }, (_, i) => `Goblin ${i + 1}`);
const rows = names.map((label, i) =>
  combatant({ id: `g${i}`, label, initiative: 20 - i, hitPointsCurrent: 7, hitPointsMax: 7 }),
);
const onTurnOf = (i: number) => encounter({ combatants: rows, currentCombatantId: `g${i}` });

type Fixture = ComponentFixture<OrderList>;

async function settle(fixture: Fixture): Promise<void> {
  fixture.detectChanges();
  await fixture.whenStable();
}

async function draw(turn: number, over: { folded?: boolean } = {}): Promise<Fixture> {
  const fixture = TestBed.createComponent(OrderList);
  fixture.componentRef.setInput('encounter', onTurnOf(turn));
  fixture.componentRef.setInput('folded', over.folded ?? false);
  document.body.append(fixture.nativeElement);
  await settle(fixture);
  return fixture;
}

async function pass(fixture: Fixture, to: number): Promise<void> {
  moves.length = 0;
  fixture.componentRef.setInput('encounter', onTurnOf(to));
  await settle(fixture);
}

const el = (f: Fixture) => f.nativeElement as HTMLElement;
const list = (f: Fixture) => el(f).querySelector<HTMLElement>('.order__scroll, .strip__list')!;
const held = (f: Fixture) => el(f).querySelector<HTMLElement>('.mo-held');

async function handScroll(f: Fixture, top: number): Promise<void> {
  list(f).scrollTop = top;
  list(f).dispatchEvent(new Event('scroll'));
  await settle(f);
}

describe('the row of the turn', () => {
  beforeEach(() => {
    scrolls.clear();
    moves.length = 0;
    pageMoves = 0;
    fakeLayout();
    // The wide layout, where the list's own column scrolls: jsdom's window is narrower than that.
    const wide = document.createElement('style');
    wide.textContent = 'html body .order__scroll.order__scroll { overflow-y: auto }';
    document.head.append(wide);
    restore.push(() => wide.remove());
    stub(window, 'scrollBy', { value: () => pageMoves++ });
    stub(window, 'scrollTo', { value: () => pageMoves++ });
  });

  afterEach(() => {
    restore
      .splice(0)
      .reverse()
      .forEach((undo) => undo());
    document.querySelectorAll('.app-bar, .phone__bar').forEach((e) => e.remove());
    vi.unstubAllGlobals();
  });

  /** The row before the turn's stands at the top of the list (its 4 px of padding kept). */
  const oneAbove = (turn: number) => {
    expect(list(f).scrollTop).toBeGreaterThanOrEqual((turn - 1) * ROW - 4);
    expect(list(f).scrollTop).toBeLessThanOrEqual((turn - 1) * ROW);
  };
  let f: Fixture;

  it('is in place at the first draw, with one row above it and no glide', async () => {
    f = await draw(6);
    oneAbove(6);
    expect(moves.map((m) => m.behavior)).toEqual(['auto']);
  });

  it('is followed by the list when the turn passes, and the page does not move', async () => {
    f = await draw(2);
    await pass(f, 7);
    oneAbove(7);
    expect(moves.map((m) => m.behavior)).toEqual(['smooth']);
    expect(pageMoves).toBe(0);
  });

  it('jumps instead of gliding when the reader asks for less motion', async () => {
    vi.stubGlobal('matchMedia', (q: string) => ({ matches: q.includes('reduce') }));
    f = await draw(2);
    await pass(f, 7);
    expect(moves.map((m) => m.behavior)).toEqual(['auto']);
  });

  it("goes only as far as the list's end lets it", async () => {
    f = await draw(2);
    await pass(f, 11);
    expect(list(f).scrollTop).toBe(12 * ROW - VIEW);
  });

  it('leaves the list while the focus is in it', async () => {
    f = await draw(2);
    el(f).querySelector<HTMLElement>('.row__head')!.focus();
    await pass(f, 7);
    expect(moves).toEqual([]);
  });

  const underPointer = (x: Fixture) =>
    vi.spyOn(el(x), 'matches').mockImplementation((selector: string) => selector === ':hover');

  it('leaves the list while the pointer is in it, and follows again once it is gone', async () => {
    f = await draw(2);
    const pointer = underPointer(f);
    await pass(f, 7);
    expect(moves).toEqual([]);
    pointer.mockRestore();
    await pass(f, 8);
    oneAbove(8);
  });

  it('places a list that is drawn anew even under the pointer', async () => {
    f = await draw(6, { folded: true });
    underPointer(f);
    el(f).querySelector<HTMLElement>('.strip__fold')!.click();
    await settle(f);
    oneAbove(6);
  });

  it('shows the row a token of the strip opened, not the row of the turn', async () => {
    f = await draw(2, { folded: true });
    el(f).querySelectorAll<HTMLElement>('.strip__token')[9].click();
    await settle(f);
    oneAbove(9);
  });

  it('leaves the list while a menu of it is open', async () => {
    f = await draw(2);
    el(f).querySelector<HTMLElement>('.row__head')!.click();
    await settle(f);
    el(f).querySelector<HTMLElement>('.row__more')!.click();
    await settle(f);
    (document.activeElement as HTMLElement).blur();
    await pass(f, 7);
    expect(moves).toEqual([]);
  });

  it('leaves the list while a question in it is open', async () => {
    f = await draw(2);
    (f.componentInstance as unknown as { marking: { set(id: string): void } }).marking.set('g1');
    await settle(f);
    (document.activeElement as HTMLElement).blur();
    await pass(f, 7);
    expect(moves).toEqual([]);
  });

  it('holds the same row at the edge it would leave by, and lets it go once it fits', async () => {
    f = await draw(6);
    const words = el(f).querySelector('.row--turn')!.textContent;
    await handScroll(f, 520);
    expect(held(f)?.dataset['combatant']).toBe('g6');
    expect(held(f)?.style.top).not.toBe('');
    expect(held(f)?.classList).toContain('mo-held--top');
    await handScroll(f, 0);
    expect(held(f)?.classList).toContain('mo-held--bottom');
    await handScroll(f, 300);
    expect(held(f)).toBeNull();
    expect(el(f).querySelectorAll('[data-combatant="g6"]').length).toBe(1);
    expect(el(f).querySelector('.row--turn')!.textContent).toBe(words);
  });

  it('keeps room beside the held row for what takes the focus', async () => {
    f = await draw(6);
    await handScroll(f, 520);
    expect(parseFloat(list(f).style.scrollPaddingTop)).toBeGreaterThanOrEqual(ROW);
    await handScroll(f, 0);
    expect(parseFloat(list(f).style.scrollPaddingBottom)).toBeGreaterThanOrEqual(ROW);
    await handScroll(f, 300);
    expect(list(f).style.scrollPaddingTop + list(f).style.scrollPaddingBottom).toBe('');
  });

  it('counts the rows under a held row as still below', async () => {
    f = await draw(6);
    await handScroll(f, 0);
    // Rows of 60 in 200, the turn's row held over the last 60: rows 4 to 12 are out of sight, but for the held one.
    expect(el(f).querySelector('.order__more')?.textContent).toContain('Mais 8 abaixo');
  });

  it('holds the row at the foot of the window when the list ends under it', async () => {
    stub(window, 'innerHeight', { get: () => VIEW - 50 });
    f = await draw(6);
    await handScroll(f, 0);
    // 50 px of the list are under the window; 12 of them are its own padding.
    expect(held(f)?.style.bottom).toBe('38px');
    expect(el(f).querySelector('.order__more')?.textContent).toContain('Mais 9 abaixo');
  });

  it('does not hold a row that has the focus in what holding would close', async () => {
    f = await draw(6);
    el(f).querySelector<HTMLElement>('.row--turn .row__head')!.click();
    await settle(f);
    el(f).querySelector<HTMLElement>('.row--turn .row__conditions')!.focus();
    await handScroll(f, 520);
    expect(held(f)).toBeNull();
  });

  const turnRow = () => el(f).querySelector<HTMLElement>('.row--turn')!;

  async function openTurnRow(): Promise<void> {
    turnRow().querySelector<HTMLElement>('.row__head')!.click();
    await settle(f);
  }

  it('says a held row that was open is closed, until it is let go', async () => {
    f = await draw(6);
    await openTurnRow();
    const head = turnRow().querySelector('.row__head')!;
    await handScroll(f, 520);
    expect(held(f)).not.toBeNull();
    expect(head.getAttribute('aria-expanded')).toBe('false');
    await handScroll(f, 300);
    expect(head.getAttribute('aria-expanded')).toBe('true');
  });

  it('keeps the room of what it closes on the next row, so the end of the list does not push it away', async () => {
    f = await draw(6);
    const next = turnRow().nextElementSibling as HTMLElement;
    await handScroll(f, 520);
    expect(held(f)?.style.marginBottom).toBe('');
    expect(next.style.marginTop).not.toBe('');
    await handScroll(f, 300);
    expect(next.style.marginTop).toBe('');
  });

  const asks = (signal: 'marking' | 'removing') =>
    (f.componentInstance as unknown as Record<string, { set(id: string): void }>)[signal].set('g6');

  it.each(['marking', 'removing'] as const)(
    'does not hold a row with a question in it (%s)',
    async (signal) => {
      f = await draw(6);
      await openTurnRow();
      asks(signal);
      await settle(f);
      (document.activeElement as HTMLElement).blur();
      await handScroll(f, 520);
      expect(held(f)).toBeNull();
    },
  );

  it('brings a held row back to its place when it is pressed', async () => {
    f = await draw(6);
    await handScroll(f, 520);
    held(f)!.querySelector<HTMLElement>('.row__head')!.click();
    await settle(f);
    oneAbove(6);
    expect(held(f)).toBeNull();
    expect(el(f).querySelector('.row--turn .row__open')).not.toBeNull();
  });

  it('follows and holds in the folded strip too', async () => {
    f = await draw(2, { folded: true });
    await pass(f, 7);
    expect(list(f).scrollTop).toBeGreaterThan(5 * ROW);
    await handScroll(f, 520);
    expect(held(f)?.querySelector('button')?.getAttribute('aria-label')).toContain('Goblin 8');
  });

  const shared = (ids: string[]) =>
    encounter({
      combatants: rows.map((c, i) =>
        i === 6 || i === 7 ? combatant({ ...c, initiative: 14, defeated: !ids.includes(c.id) }) : c,
      ),
      turnGroupIds: ids,
      currentCombatantId: ids[0],
    });

  async function drawShared(): Promise<void> {
    f = await draw(2);
    f.componentRef.setInput('encounter', shared(['g6', 'g7']));
    await settle(f);
  }

  it('holds a shared turn as one box', async () => {
    await drawShared();
    await handScroll(f, 520);
    expect(held(f)?.querySelector('app-order-group')).not.toBeNull();
    expect(held(f)?.querySelectorAll('li.row').length).toBe(2);
  });

  it('does not move when a shared turn loses one of its members', async () => {
    await drawShared();
    moves.length = 0;
    f.componentRef.setInput('encounter', shared(['g7']));
    await settle(f);
    expect(moves).toEqual([]);
  });

  it('holds at the edge of what scrolls a list that does not, and only a press moves it', async () => {
    const rail = document.createElement('div');
    rail.className = 'rail';
    // What an area did stays over the rail's top while it scrolls.
    rail.innerHTML = '<p class="tri__area"></p>';
    rail.style.overflowY = 'auto';
    const pressed = vi.fn();
    rail.scrollBy = pressed;
    document.body.append(rail);
    f = await draw(2);
    rail.append(el(f));
    list(f).style.overflowY = 'visible';
    const railTo = async (top: number) => {
      rail.scrollTop = top;
      rail.dispatchEvent(new Event('scroll'));
      await settle(f);
    };
    await pass(f, 6);
    await railTo(0);
    expect(held(f)?.classList).toContain('mo-held--bottom');
    expect(held(f)?.style.bottom).toBe('0px');
    expect(parseFloat(rail.style.scrollPaddingBottom)).toBeGreaterThanOrEqual(ROW);
    await railTo(500);
    expect(held(f)?.classList).toContain('mo-held--top');
    expect(held(f)?.style.top).toBe('50px');
    expect(parseFloat(rail.style.scrollPaddingTop)).toBeGreaterThanOrEqual(ROW);
    held(f)!.querySelector<HTMLElement>('.row__head')!.click();
    await settle(f);
    expect(pressed).toHaveBeenCalledTimes(1);
    await railTo(200);
    expect(held(f)).toBeNull();
    expect(rail.style.scrollPaddingTop + rail.style.scrollPaddingBottom).toBe('');
    expect(moves).toEqual([]);
    expect(pageMoves).toBe(0);
    // A list that goes away with its row held (the window crosses 1280 px) leaves nothing on the rail.
    await railTo(0);
    expect(rail.style.scrollPaddingBottom).not.toBe('');
    f.destroy();
    expect(rail.style.scrollPaddingTop + rail.style.scrollPaddingBottom).toBe('');
    rail.remove();
  });

  it('asks the page for room beside the row held where the page scrolls', async () => {
    vi.stubGlobal(
      'ResizeObserver',
      class {
        observe(): void {}
        disconnect(): void {}
      },
    );
    const bar = document.createElement('div');
    bar.className = 'phone__bar';
    document.body.append(bar);
    f = await draw(2);
    list(f).style.overflowY = 'visible';
    el(f).querySelector<HTMLElement>('[data-combatant="g11"]')!.style.position = 'sticky';
    await pass(f, 11);
    expect(held(f)).not.toBeNull();
    expect(document.documentElement.style.scrollPaddingBottom).not.toBe('');
    f.destroy();
    TestBed.tick();
  });

  it("holds between the app's bar and the turn's bar where the page scrolls, and never moves the page", async () => {
    const bars = ['app-bar', 'phone__bar'].map((c) => {
      const bar = document.createElement('div');
      bar.className = c;
      document.body.append(bar);
      return bar;
    });
    expect(bars.length).toBe(2);
    f = await draw(2);
    list(f).style.overflowY = 'visible';
    await pass(f, 11);
    expect(moves).toEqual([]);
    expect(held(f)?.classList).toContain('mo-held--bottom');
    expect(held(f)?.style.bottom).toBe(`${window.innerHeight - 500}px`);
    stub(window, 'scrollY', { get: () => 700 });
    document.dispatchEvent(new Event('scroll'));
    await settle(f);
    expect(held(f)?.classList).toContain('mo-held--top');
    expect(held(f)?.style.top).toBe('64px');
    expect(pageMoves).toBe(0);
  });
});
