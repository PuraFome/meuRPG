import { type Injector, afterNextRender } from '@angular/core';

const fields = (host: HTMLElement, kinds: string) =>
  Array.from(host.querySelectorAll<HTMLInputElement>(`[data-roll] :is(${kinds}) input`));

/** Whether a d20 is typed in one of the fields of the roll. */
export function typedDice(host: HTMLElement): boolean {
  return fields(host, 'app-roll-picker, app-multi-roll').some((f) => !!f.value);
}

/** The sentence that says how many d20 the attack takes now. */
export function diceAsked(count: 1 | 2): string {
  return count === 1
    ? 'O ataque leva só um d20: digite de novo.'
    : 'O ataque leva dois d20: digite os dois.';
}

/**
 * The server takes another number of d20 for the one attack (the mode changed since the options were read): the fields change, what
 * was typed and still fits is typed again, and this is the sentence that says why. Call it while the old fields are still drawn.
 */
export function askDice(count: 1 | 2, host: HTMLElement, injector: Injector): string {
  const all = () => fields(host, 'app-extra-dice, app-roll-picker, app-multi-roll');
  const kept = all().map((f) => f.value);
  afterNextRender(
    () =>
      all().forEach((field, i) => {
        if (kept[i]) {
          field.value = kept[i];
          field.dispatchEvent(new Event('input'));
        }
      }),
    { injector },
  );
  return diceAsked(count);
}
