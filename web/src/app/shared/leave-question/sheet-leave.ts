import { DestroyRef, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { filter } from 'rxjs';

import { LeaveQuestion, typedIn } from './leave-question';
import { OpenSheets } from './open-sheets';

/**
 * The question of a sheet over a page that holds something typed (#1641): the route guard and the browser's own question
 * ask by it, and the sheet draws `app-leave-question`. The sheet is opened with `closeOnNavigation: false`, so it is
 * still there to ask, and `close` runs once a navigation to another page ended. Call it in the sheet's field
 * initializers, with where the text is ("em “Última carga”") or `null`.
 */
export function asksInSheet(where: () => string | null, close: () => void): LeaveQuestion {
  const leave = new LeaveQuestion(
    () => {
      const typed = where();
      return typed === null ? null : typedIn(typed);
    },
    { browser: true },
  );
  inject(DestroyRef).onDestroy(inject(OpenSheets).add(() => leave.confirm()));
  const router = inject(Router);
  const path = () => router.url.split(/[?#]/)[0];
  const opened = path();
  router.events
    .pipe(
      filter((e) => e instanceof NavigationEnd),
      takeUntilDestroyed(),
    )
    .subscribe(() => {
      if (path() !== opened) {
        close();
      }
    });
  return leave;
}
