import { InjectionToken, Type } from '@angular/core';

/** What the lazy reporter offers. */
export interface ErrorReporter {
  report(error: unknown): void;
}

/** Whether this build reports its errors. */
export const BROWSER_REPORTS = new InjectionToken<boolean>('BROWSER_REPORTS', {
  factory: () => false,
});

/** Loads the reporter. */
export const BROWSER_REPORTER = new InjectionToken<() => Promise<Type<ErrorReporter>>>(
  'BROWSER_REPORTER',
  { factory: () => () => Promise.reject(new Error('no reporter')) },
);
