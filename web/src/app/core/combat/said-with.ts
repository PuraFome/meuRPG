import { computed, type Signal, untracked } from '@angular/core';

/**
 * `read`, live while `answer` is falsy. Once it is not, what was said stays: it is worked out again only when what `answer`
 * reads changes (the result's own damage arriving), and what `read` reads besides is taken as it is at that moment.
 */
export function saidWith<T>(answer: () => unknown, read: () => T): Signal<T> {
  return computed(() => (answer() ? untracked(read) : read()));
}
