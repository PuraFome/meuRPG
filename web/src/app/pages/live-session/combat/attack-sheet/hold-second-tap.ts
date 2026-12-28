import { DOCUMENT, DestroyRef, inject } from '@angular/core';

/**
 * A click can replace the sheet's view at once (a pointer pick goes on to the roll), so the second tap of the same gesture
 * falls on what the person never saw: a button, or the head or the backdrop of a sheet that got shorter. The browser counts
 * the taps at one place (`detail`): a later one presses nothing when the view is not the one the first fell on. A key or a
 * screen reader clicks with `detail` 0 and always counts. Call it in the sheet's injection context: it listens on the whole
 * document, in the capture phase, while the sheet lives.
 *
 * What it returns is the sheet's note that a mouse or a finger went down on a row; a press held back leaves none.
 */
export function holdSecondTap(view: () => string): { pointed: boolean } {
  const press = { pointed: false };
  const document = inject(DOCUMENT);
  let tapped: string | null = null;
  const click = (e: MouseEvent) => {
    if (e.detail === 1) {
      tapped = view();
    } else if (e.detail > 1 && tapped !== null && tapped !== view()) {
      e.preventDefault();
      e.stopPropagation();
      press.pointed = false;
    }
  };
  document.addEventListener('click', click, true);
  inject(DestroyRef).onDestroy(() => document.removeEventListener('click', click, true));
  return press;
}
