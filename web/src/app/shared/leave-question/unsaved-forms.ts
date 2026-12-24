import { DestroyRef, Injectable, inject } from '@angular/core';

/** The small forms of one page: each says where something is typed and not saved, or `null`. The page provides it. */
@Injectable()
export class UnsavedForms {
  where(): string | null {
    return null;
  }

  add(_form: () => string | null): () => void {
    return () => undefined;
  }
}

/** Registers a small form with its page, if the page keeps any; it is taken off with the form. */
export function keepsTyped(where: () => string | null): void {
  const forms = inject(UnsavedForms, { optional: true });
  if (forms) {
    inject(DestroyRef).onDestroy(forms.add(where));
  }
}
