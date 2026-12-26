import { signal } from '@angular/core';

import type { LoggedAttack } from '../../../../core/combat/combat-derived';

/** What the card knows when a roll is sent: the creature's lines of the log and the server's count of this turn. */
export interface Seen {
  readonly lines: readonly LoggedAttack[];
  /** The log was read: without it `lines` says nothing of what is older than the roll. */
  readonly logRead: boolean;
  readonly made: number;
}

/** An attack rolled on the card, with the ids of the lines the log had of its creature when the roll was sent. */
export interface SentRoll {
  readonly key: string;
  readonly before: ReadonlySet<string>;
}

/** Where the turn stood at its first roll on the card sent with the log read. */
export interface TurnStart {
  readonly ids: ReadonlySet<string>;
  readonly made: number;
}

/**
 * The keys of the attacks a creature made this turn, as far as the log and the card know. A roll with no line of its own
 * (`matched`) is not in the log yet. Every roll is known once, whether or not the line it took is one of this turn's
 * (`turnLines`).
 */
export function attacksKnown(
  logged: readonly LoggedAttack[],
  made: number,
  rolls: readonly SentRoll[] = [],
  since: TurnStart | null = null,
): string[] {
  const { inLog, waiting } = matched(logged, rolls);
  const keys = turnLines(logged, made, since).map((l) => l.key);
  return [...waiting, ...missingFrom(keys, inLog), ...keys];
}

/**
 * The rolls' keys, split by whether the log has their line: each roll, in the order they were sent, takes the oldest line
 * of its key that is new to it and that no earlier roll took.
 */
function matched(logged: readonly LoggedAttack[], rolls: readonly SentRoll[]) {
  const claimed = new Set<string>();
  const waiting: string[] = [];
  const inLog: string[] = [];
  const oldestFirst = [...logged].reverse();
  for (const roll of rolls) {
    const line = oldestFirst.find(
      (l) => l.key === roll.key && !roll.before.has(l.id) && !claimed.has(l.id),
    );
    if (line) {
      claimed.add(line.id);
      inLog.push(roll.key);
    } else {
      waiting.push(roll.key);
    }
  }
  return { inLog, waiting };
}

/**
 * The log's lines of this turn. The log (`logged`, newest first) marks no start of a turn. With `since`, they are every
 * line that came after it, so a log read ahead of the server's count takes no attack back, and as many older ones as the
 * count had then. Without it they are the newest lines, as many as the count `made`.
 */
function turnLines(
  logged: readonly LoggedAttack[],
  made: number,
  since: TurnStart | null,
): readonly LoggedAttack[] {
  if (!since) {
    return logged.slice(0, made);
  }
  const older = logged.filter((l) => since.ids.has(l.id)).slice(0, Math.min(since.made, made));
  return [...logged.filter((l) => !since.ids.has(l.id)), ...older];
}

/** The keys of `wanted` that `keys` has no entry for, one entry for each. */
function missingFrom(keys: readonly string[], wanted: readonly string[]): string[] {
  const missing = [...wanted];
  for (const key of keys) {
    const at = missing.indexOf(key);
    if (at >= 0) {
      missing.splice(at, 1);
    }
  }
  return missing;
}

/** The attack the master picked by hand, with what was there of it then. */
interface Pick {
  readonly key: string;
  /** The ids of the lines of its key the log had; `null` while the log was not read. */
  readonly before: ReadonlySet<string> | null;
  /** The rolls of its key sent earlier whose line the log did not have: the first new lines are theirs. */
  readonly awaited: number;
}

interface CreatureTurn {
  readonly hand: Pick | null;
  readonly since: TurnStart | null;
  readonly rolls: readonly SentRoll[];
}

const UNTOUCHED: CreatureTurn = { hand: null, since: null, rolls: [] };

/** What the card did with each creature's attacks: a joint turn goes from one to another and back. */
export class RoutineMemory {
  private readonly turns = signal<ReadonlyMap<string, CreatureTurn>>(new Map());

  /**
   * The pick by hand that still stands, or `''`. It is over once the log has a new line of its attack, after those the
   * earlier rolls still await. A roll held for a reaction writes its line only when it is made. Picked with the log not
   * read, the line has to be one of this turn.
   */
  hand(id: string, logged: readonly LoggedAttack[] | null, made: number): string {
    const { hand, since } = this.of(id);
    if (!hand) {
      return '';
    }
    const { key, before, awaited } = hand;
    const lines = before ? (logged ?? []) : turnLines(logged ?? [], made, since);
    const written = lines.filter((l) => l.key === key && !before?.has(l.id)).length;
    return written > awaited ? '' : key;
  }

  known(id: string, logged: readonly LoggedAttack[], made: number): string[] {
    const { rolls, since } = this.of(id);
    return attacksKnown(logged, made, rolls, since);
  }

  pick(id: string, key: string, logged: readonly LoggedAttack[] | null): void {
    const turn = this.of(id);
    const before = logged && new Set(logged.filter((l) => l.key === key).map((l) => l.id));
    const awaited = matched(logged ?? [], turn.rolls).waiting.filter((k) => k === key).length;
    this.set(id, { ...turn, hand: { key, before, awaited } });
  }

  /** `seen` is what the card knew when the roll was sent. A pick by hand is spent. */
  rolled(id: string, key: string, seen: Seen): void {
    const turn = this.of(id);
    const before = new Set(seen.lines.map((l) => l.id));
    this.set(id, {
      hand: null,
      since: turn.since ?? (seen.logRead ? { ids: before, made: seen.made } : null),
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
