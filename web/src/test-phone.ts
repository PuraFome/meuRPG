import { onTestFinished, vi } from 'vitest';

/** The width of a map's box on the phone, and the height of its window. */
export const PHONE_WIDTH = 354;
export const PHONE_HEIGHT = 320;

/** A screen for one test: `phone` answers the width queries, `coarse` the pointer ones; every box measures the phone's. It is
 * called in the test (a hook registered there would not run), and is undone when that test ends, with any other global it stubs. */
export function stubScreen(phone: boolean, coarse = phone): void {
  onTestFinished(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('max-width') ? phone : coarse,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe = () => undefined;
      unobserve = () => undefined;
      disconnect = () => undefined;
    },
  );
  vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(PHONE_WIDTH);
  vi.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(PHONE_HEIGHT);
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue({
    left: 0,
    top: 0,
    width: PHONE_WIDTH,
    height: PHONE_HEIGHT,
  } as DOMRect);
}

/** The side of a square of the map as drawn, in px; `null` while the whole map is fitted. */
export function squareSide(el: HTMLElement, columns: number): number | null {
  const width = el.querySelector<HTMLElement>('.cm')!.style.width;
  return width ? parseFloat(width) / columns : null;
}

/** The scroll that puts the middle of a square in the middle of the window. */
export function centred(col: number, row: number, side: number): number[] {
  return [(col + 0.5) * side - PHONE_WIDTH / 2, (row + 0.5) * side - PHONE_HEIGHT / 2];
}
