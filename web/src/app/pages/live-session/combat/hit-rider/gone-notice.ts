import { computed, signal } from '@angular/core';

/** An offer that left without this page's answer: "Onda de Choque em Goblin 1", and whether the turn took it. */
interface Lapse {
  readonly id: string;
  readonly what: string;
  readonly passed: boolean;
}

/** The characters that fit in the two lines of the notice on a phone of 390 px. */
const BUDGET = 72;

/** The turns after the one it was raised in that the notice does not survive. */
const TURNS = 2;

/** The sentences with the first `named` lapses; the rest are counted. */
function sentence(passed: readonly Lapse[], dead: readonly Lapse[], named: number): string {
  const said: string[] = [];
  if (passed.length > 0) {
    const verb = passed.length > 1 ? 'Ficaram' : 'Ficou';
    const names = passed.slice(0, named).map((l) => l.what);
    said.push(`A vez passou. ${verb} sem resposta: ${names.join(', ')}`);
  }
  for (const l of dead.slice(0, Math.max(0, named - passed.length))) {
    said.push(`${l.what} não vale mais`);
  }
  const more = passed.length + dead.length - named;
  // After a sentence "não vale mais" a comma sets the count apart; after the list of names it reads on.
  const join = named > passed.length ? ', e mais' : ' e mais';
  const text = said.join('. ');
  return more > 0 ? `${text}${join} ${more}.` : `${text}.`;
}

/** The longest sentence that fits the budget, always naming one. */
function fitted(lapses: readonly Lapse[]): string {
  const passed = lapses.filter((l) => l.passed);
  const dead = lapses.filter((l) => !l.passed);
  let named = lapses.length;
  while (named > 1 && sentence(passed, dead, named).length > BUDGET) {
    named--;
  }
  return named > 0 ? sentence(passed, dead, named) : '';
}

/**
 * What passed without an answer, in one notice. It stays through the turn that follows the one it was raised in and goes
 * with the one after; another lapse joins it and starts that life again.
 */
export class GoneNotice {
  private readonly lapses = signal<readonly Lapse[]>([]);
  readonly text = computed(() => fitted(this.lapses()));
  private turns = 0;

  add(id: string, what: string, passed: boolean): void {
    this.turns = 0;
    this.lapses.update((all) => [...all, { id, what, passed }]);
  }

  /** The turn on screen changed. */
  turned(): void {
    if (++this.turns >= TURNS) {
      this.clear();
    }
  }

  clear(): void {
    this.lapses.set([]);
  }
}
