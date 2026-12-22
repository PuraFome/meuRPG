import { InjectionToken, Type, isDevMode } from '@angular/core';

/** What the lazy reporter offers. */
export interface ErrorReporter {
  report(error: unknown): void;
}

/** Whether this build reports its errors: a development build sends nothing. */
export const BROWSER_REPORTS = new InjectionToken<boolean>('BROWSER_REPORTS', {
  factory: () => !isDevMode(),
});

/** Loads the reporter, out of the initial bundle. */
export const BROWSER_REPORTER = new InjectionToken<() => Promise<Type<ErrorReporter>>>(
  'BROWSER_REPORTER',
  { factory: () => () => import('./browser-report').then((m) => m.BrowserReporter) },
);
