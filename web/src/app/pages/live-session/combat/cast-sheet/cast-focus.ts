import {
  type ElementRef,
  Injector,
  type Signal,
  afterNextRender,
  effect,
  inject,
  untracked,
} from '@angular/core';

import type { AreaStep } from '../../../../shared/area-picker/area-step';

type Button = Signal<ElementRef<HTMLButtonElement> | undefined>;

/**
 * Where the focus goes as the steps of an area change. Step 2 opens on its title; with nobody inside, on "Mudar o local",
 * the safe answer. "Ninguém está marcado." sends it to "Voltar à lista". Called where there is an injection context.
 */
export function focusAreaSteps(
  now: { step: () => string | undefined; nobody: () => boolean; unmarked: () => boolean },
  places: { title: Signal<AreaStep | undefined>; change: Button; back: Button },
): void {
  const injector = inject(Injector);
  const drawn = (focus: () => void) => untracked(() => afterNextRender(focus, { injector }));
  effect(() => {
    const step = now.step();
    const nobody = now.nobody();
    if (step === 'list') {
      drawn(() => (nobody ? places.change()?.nativeElement.focus() : places.title()?.focus()));
    }
  });
  effect(() => {
    if (now.unmarked()) {
      drawn(() => places.back()?.nativeElement.focus());
    }
  });
}
