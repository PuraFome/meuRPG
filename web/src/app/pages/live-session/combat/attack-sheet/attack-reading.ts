/**
 * What an open attack sheet does while its turn's options change under it: it offers no roll while they are read, and
 * goes back to the targets when the one picked is offered no more. Call `watchTarget` in the sheet's injection context.
 */

import { type Signal, computed, effect, untracked } from '@angular/core';

import { OptionsReading } from '../options-reading';
import type { AttackSheetData } from './attack-sheet-types';
import { sheetTargetRows } from './attack-sheet-view';
import { spentOf } from './attack-spent';
import type { AttackState } from './attack-state';

/** An opportunity attack reads its offer, not the turn's options. */
export function readingOf(data: AttackSheetData): Signal<boolean> {
  return computed(() => !data.opportunity && !!data.reading?.());
}

export { OptionsReading };

/** What the attack spent, counted from the options as they were when it rolled. */
export function spentNow(s: AttackState, name: string, cantrip: boolean): Signal<string> {
  return computed(() => spentOf({ ...s.data, ...s.far() }, name, cantrip));
}

/** The lines that say why the roll is off, or what it is. */
export function rollLinesOf(
  dups: { readonly describedBy: () => string },
  far: { readonly describedBy: () => string },
  reading: () => boolean,
): Signal<string> {
  return computed(() =>
    [dups.describedBy(), far.describedBy(), reading() ? 'attack-reading' : '']
      .filter(Boolean)
      .join(' '),
  );
}

/** The rows of the target list, as the options have the targets now. */
export function rowsOf(
  s: AttackState,
  thrown: boolean,
  attack: Parameters<typeof sheetTargetRows>[2],
): Signal<ReturnType<typeof sheetTargetRows>> {
  return computed(() => sheetTargetRows({ ...s.data, targets: s.far().targets }, thrown, attack));
}

/** The target picked left the list, or can no longer be attacked: back to the list, saying so. */
export function watchTarget(
  s: AttackState,
  target: () => { readonly blocked?: string } | null,
  reading: () => boolean,
  back: () => void,
): void {
  const opened = s.far();
  effect(() => {
    // A target tapped on the map is checked against the list the sheet opens with too: it may be a newer one.
    const changed = s.far() !== opened || !!s.data.fromMap;
    const gone = target();
    const lost = changed && s.stage() === 'roll' && !s.data.opportunity;
    const read = !reading();
    untracked(() => {
      if (lost && read && (!gone || gone.blocked)) {
        back();
        s.targetId.set(null);
        s.error.set('O alvo escolhido não pode mais ser atacado. Escolha outro.');
      }
    });
  });
}

/**
 * A click can replace the sheet's view at once (a pointer pick goes on to the roll), so the second tap of the same gesture
 * falls on a button the person never saw. The browser counts the taps at one place (`detail`): a later one presses nothing
 * when the view is not the one the first fell on. A key or a screen reader clicks with `detail` 0 and always counts.
 */
export function holdSecondTap(
  within: () => { readonly nativeElement: HTMLElement } | undefined,
  view: () => string,
): void {
  let tapped: string | null = null;
  const click = (e: MouseEvent) => {
    if (e.detail === 1) {
      tapped = view();
    } else if (e.detail > 1 && tapped !== null && tapped !== view()) {
      e.preventDefault();
      e.stopPropagation();
    }
  };
  // In the capture phase, before the button, the card or the label under the finger hears it.
  effect((onCleanup) => {
    const el = within()?.nativeElement;
    el?.addEventListener('click', click, true);
    onCleanup(() => el?.removeEventListener('click', click, true));
  });
}
