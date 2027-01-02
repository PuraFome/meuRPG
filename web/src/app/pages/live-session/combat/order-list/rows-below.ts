/** Half a pixel of rounding. */
const SUBPIXEL = 0.5;

/** How many rows of a scrolling list lie wholly below the room it has: "Mais 6 abaixo". */
export function rowsBelow(el: HTMLElement | undefined): number {
  if (!el || el.scrollHeight <= el.clientHeight + 1) {
    return 0;
  }
  // The turn's row held at the foot ends the room, and is in sight itself.
  const held = el.querySelector<HTMLElement>('.mo-held');
  const foot = held?.classList.contains('mo-held--bottom') ? held.offsetHeight : 0;
  const end = el.getBoundingClientRect().bottom;
  const bottom = foot ? Math.min(end, window.innerHeight) - foot : end;
  return Array.from(el.querySelectorAll<HTMLElement>('li.row')).filter(
    (row) => !held?.contains(row) && row.getBoundingClientRect().top >= bottom - SUBPIXEL,
  ).length;
}

/** "Mais N abaixo": the next screenful, less what the held row of the turn takes of it. */
export function pageDown(el: HTMLElement | undefined): void {
  const held = el?.querySelector<HTMLElement>('.mo-held')?.offsetHeight ?? 0;
  el?.scrollTo({ top: el.scrollTop + el.clientHeight - held, behavior: 'smooth' });
}
