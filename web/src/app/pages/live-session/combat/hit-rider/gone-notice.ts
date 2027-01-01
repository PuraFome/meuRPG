import { computed, signal } from '@angular/core';

import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { sameTurn, turnSeen } from '../../../../core/combat/turn-left';

/** An offer that left without this page's answer: "Onda de Choque em Goblin 1", and whether the turn took it. */
interface Lapse {
  readonly what: string;
  readonly passed: boolean;
}

/** The characters that fit in the two lines of the notice on a phone of 390 px. */
const BUDGET = 72;

/** The turns after the one it was raised in that the notice does not survive. */
const TURNS = 2;

/** The sentences with the first `named` lapses; the rest are counted, each kind in its own words. */
function sentence(passed: readonly Lapse[], dead: readonly Lapse[], named: number): string {
  const said: string[] = [];
  if (passed.length > 0) {
    const verb = passed.length > 1 ? 'Ficaram' : 'Ficou';
    const names = passed.slice(0, named).map((l) => l.what);
    const more = passed.length - names.length;
    const rest = more > 0 ? ` e mais ${more}` : '';
    said.push(`A vez passou. ${verb} sem resposta: ${names.join(', ')}${rest}`);
  }
  const told = dead
    .slice(0, Math.max(0, named - passed.length))
    .map((l) => `${l.what} não vale mais`);
  const more = dead.length - told.length;
  if (more > 0 && told.length > 0) {
    told[told.length - 1] += `, e mais ${more}`;
  } else if (more > 0) {
    told.push(more > 1 ? `Outras ${more} não valem mais` : 'Outra não vale mais');
  }
  return `${[...said, ...told].join('. ')}.`;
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

const PASSED = 'A vez passou.';

/** The lapses' sentence, and that the turn passed when a sheet closed with it. */
function said(lapses: string, closed: boolean): string {
  return !closed || lapses.startsWith(PASSED) ? lapses : `${PASSED} ${lapses}`.trim();
}

/**
 * What passed without an answer, in one notice. It stays through the turn that follows the one it was raised in and goes
 * with the one after; another lapse joins it and starts that life again.
 */
export class GoneNotice {
  private readonly lapses = signal<readonly Lapse[]>([]);
  private readonly closed = signal(false);
  readonly text = computed(() => said(fitted(this.lapses()), this.closed()));
  private turns = 0;
  private seen: ReturnType<typeof turnSeen> | null = null;

  add(what: string, passed: boolean): void {
    this.turns = 0;
    this.lapses.update((all) => [...all, { what, passed }]);
  }

  /** A sheet with something unsent closed with its turn: it lives as a lapse does. */
  turnPassed(): void {
    this.turns = 0;
    this.closed.set(true);
  }

  /** The combat on screen: another turn counts, and neither the group of a joint turn arriving late nor a part ending is one. */
  follow(e: Encounter): void {
    const now = turnSeen(e);
    if (this.seen && !sameTurn(this.seen, now) && ++this.turns >= TURNS) {
      this.clear();
    }
    this.seen = now;
  }

  clear(): void {
    this.lapses.set([]);
    this.closed.set(false);
  }
}
