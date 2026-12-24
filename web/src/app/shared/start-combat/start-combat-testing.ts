import { flat } from '../../core/creatures/creatures-testing';

/** What each monster kind's row of the dialog says, for the specs. */
export function kindRows(el: HTMLElement) {
  return Array.from(el.querySelectorAll('[data-testid="monster-kind"]')).map((row) => ({
    name: flat(row.querySelector('.name')),
    sub: flat(row.querySelector('.sub')),
    count: flat(row.querySelector('.n')),
    hidden: row.querySelector('[role=switch]')?.getAttribute('aria-checked'),
    word: flat(row.querySelector('.word')),
  }));
}

/** Clicks the button with that accessible name, or else that text, and waits for the dialog. */
export async function press(
  el: HTMLElement,
  settle: () => Promise<void>,
  name: string,
): Promise<void> {
  Array.from(el.querySelectorAll('button'))
    .find((b) => (b.getAttribute('aria-label') ?? flat(b)) === name)!
    .click();
  await settle();
}
