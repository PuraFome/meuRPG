import { signal } from '@angular/core';

import type { LoggedAttack } from '../../../../core/combat/combat-derived';

/** What the card knows when a roll is sent: the creature's lines of the log and the server's count of this turn. */
export interface Seen {
  readonly lines: readonly LoggedAttack[];
  readonly made: number;
}

/** An attack rolled on the card, with the ids of the lines the log had of its creature when the roll was sent. */
export interface SentRoll {
  readonly key: string;
  readonly before: ReadonlySet<string>;
}

/** Where the turn stood at its first roll on the card. */
export interface TurnStart {
  readonly ids: ReadonlySet<string>;
  readonly made: number;
}

/**
 * The keys of the attacks a creature made this turn, as far as the log and the card know. A roll is not in the log yet
 * until a line with a new id and its key is there, one line for each roll; then the log alone speaks. The log (`logged`,
 * newest first) marks no start of a turn. After a roll on the card, the turn's lines are every line that came after the
 * first one (`since`), so a log read ahead of the server's count takes no attack back, and as many older ones as the
 * count had then. With no roll, they are the newest lines, as many as the count `made`.
 */
export function attacksKnown(
  logged: readonly LoggedAttack[],
  made: number,
  rolls: readonly SentRoll[] = [],
  since: TurnStart | null = null,
): string[] {
  const claimed = new Set<string>();
  const waiting = rolls.filter((roll) => {
    const line = logged.find(
      (l) => l.key === roll.key && !roll.before.has(l.id) && !claimed.has(l.id),
    );
    if (line) {
      claimed.add(line.id);
    }
    return !line;
  });
  let lines = logged.slice(0, made);
  if (since) {
    const older = logged.filter((l) => since.ids.has(l.id)).slice(0, Math.min(since.made, made));
    lines = [...logged.filter((l) => !since.ids.has(l.id)), ...older];
  }
  return [...waiting.map((r) => r.key), ...lines.map((l) => l.key)];
}

interface CreatureTurn {
  /** The attack the master picked by hand: it stands until it is rolled. */
  readonly hand: string;
  readonly since: TurnStart | null;
  readonly rolls: readonly SentRoll[];
}

const UNTOUCHED: CreatureTurn = { hand: '', since: null, rolls: [] };

/** What the card did with each creature's attacks: a joint turn goes from one to another and back. */
export class RoutineMemory {
  private readonly turns = signal<ReadonlyMap<string, CreatureTurn>>(new Map());

  hand(id: string): string {
    return this.of(id).hand;
  }

  known(id: string, logged: readonly LoggedAttack[], made: number): string[] {
    const { rolls, since } = this.of(id);
    return attacksKnown(logged, made, rolls, since);
  }

  pick(id: string, key: string): void {
    this.set(id, { ...this.of(id), hand: key });
  }

  /** `seen` is what the card knew when the roll was sent. A pick by hand is spent. */
  rolled(id: string, key: string, seen: Seen): void {
    const turn = this.of(id);
    const before = new Set(seen.lines.map((l) => l.id));
    this.set(id, {
      hand: '',
      since: turn.since ?? { ids: before, made: seen.made },
      rolls: [...turn.rolls, { key, before }],
    });
  }

  /** An undo may have taken back a roll: the log is what says which. */
  forgetRolls(): void {
    this.turns.update((turns) => new Map([...turns].map(([id, t]) => [id, { ...t, rolls: [] }])));
  }

  /** The turn is over. */
  clear(): void {
    this.turns.set(new Map());
  }

  private of(id: string): CreatureTurn {
    return this.turns().get(id) ?? UNTOUCHED;
  }

  private set(id: string, turn: CreatureTurn): void {
    this.turns.update((turns) => new Map(turns).set(id, turn));
  }
}
