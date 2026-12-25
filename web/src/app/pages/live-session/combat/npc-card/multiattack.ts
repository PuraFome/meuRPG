import {
  type Signal,
  type WritableSignal,
  computed,
  effect,
  signal,
  untracked,
} from '@angular/core';

import {
  type Attack,
  type Creature,
  DisabledReasonCode,
  type TurnOptions,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { LoggedAttack } from '../../../../core/combat/combat-derived';
import { onChange } from './on-change';
import { RoutineMemory, type Seen } from './routine-attacks';

/** One part of a routine: "2 × Pancada", with the attack of the NPC that makes it (`''` when the card has none by that name). */
export interface RoutinePart {
  readonly name: string;
  readonly count: number;
  readonly attackKey: string;
}

/**
 * One way to spend a creature's Multiattack (SRD 5.1): the attacks the master makes one after another, each with its own
 * target. `total` counts the parts that are attacks of the stat block (a gaze or a spell is no attack roll).
 */
export interface Routine {
  /** "2 × Pancada", "1 × Mordida + 1 × Garras". */
  readonly label: string;
  readonly total: number;
  readonly parts: readonly RoutinePart[];
}

/** The attack of the card a stat block's action is: same name in Portuguese (the sheet cuts a long name at its limit). */
function attackKeyOf(name: string, attacks: readonly Attack[]): string {
  const found = attacks.find((a) => {
    const n = a.namePt || a.name;
    return n === name || (n.length > 0 && name.startsWith(n));
  });
  return found?.key ?? '';
}

/**
 * The routines of the creature's Multiattack, as the rules API sends them (`CreatureAction.multiattack`), named in
 * Portuguese and tied to the attacks the NPC has. Empty for no stat block and for a creature with no Multiattack, which
 * keeps the card as it was.
 */
export function routinesOf(creature: Creature | null, attacks: readonly Attack[]): Routine[] {
  const multi = creature?.actions.find((a) => a.multiattack.length > 0);
  if (!creature || !multi) {
    return [];
  }
  return multi.multiattack.map((routine) => {
    let total = 0;
    const parts: RoutinePart[] = [];
    const words: string[] = [];
    for (const x of routine.attacks) {
      const action = creature.actions.find((a) => a.name === x.name);
      const name = action?.namePt || action?.name || x.name;
      words.push(`${x.countText || x.count} × ${name}`);
      if (action?.hasAttack) {
        total += x.count;
        parts.push({ name, count: x.count, attackKey: attackKeyOf(name, attacks) });
      }
    }
    return { label: words.join(' + '), total, parts };
  });
}

/**
 * How many attacks of the Attack action were made this turn and how many the routine makes, from the economy the server
 * counts (0 made before the first). A step that is no attack may have taken the place of some (`replaced`): they were
 * not made, and the routine has what was made and what is left, never more than its own attacks.
 */
export function routineCount(
  total: number,
  economy: { attacksPerAction: number; attacksLeft: number; attacksReplaced?: number } | undefined,
): { made: number; of: number } {
  if (!economy) {
    return { made: 0, of: total };
  }
  const { attacksPerAction: per, attacksLeft: left, attacksReplaced: replaced = 0 } = economy;
  const made = Math.max(per - left - replaced, 0);
  return { made, of: Math.min(total, made + left) };
}

/**
 * The attack of the next part of a routine: the first, in the routine's order, with attacks left to make (`''` when none
 * has). `known` are the keys of the attacks already made this turn. An attack that nothing names rules no part out.
 */
export function nextPartKey(parts: readonly RoutinePart[], known: readonly string[]): string {
  const made = [...known];
  for (const part of parts.filter((p) => p.attackKey)) {
    let left = part.count;
    for (
      let i = made.indexOf(part.attackKey);
      left > 0 && i >= 0;
      i = made.indexOf(part.attackKey)
    ) {
      made.splice(i, 1);
      left--;
    }
    if (left > 0) {
      return part.attackKey;
    }
  }
  return '';
}

/**
 * A routine not done is under way once an attack was made, or a step that is no attack took the action first and the
 * routine's attacks are still to make (the server keeps them in `attacksLeft`).
 */
export function routineUnderWay(
  open: boolean,
  made: number,
  actionUsed: boolean,
  left: number | undefined,
): boolean {
  return open && (made > 0 || (actionUsed && (left ?? 0) > 0));
}

/** The "Ação" chip: its word and whether it reads as spent. Under way it counts the routine's attacks. */
export function actionChipOf(
  routine: Routine | null,
  turn: { underWay: boolean; done: boolean; made: number; of: number; actionUsed: boolean },
): { used: boolean; word: string } {
  if (routine && turn.underWay) {
    return { used: false, word: `${turn.made} de ${turn.of}` };
  }
  const used = routine && turn.done ? true : turn.actionUsed;
  return { used, word: used ? 'Usada' : 'Disponível' };
}

/**
 * A "Usar" that is a step of the creature's Multiattack, which the server takes without a warning while the routine holds
 * the turn's action. The screen knows that the routine does not hold it only when something else took the action of a
 * creature with more than one attack (no attack left, and none counted as made); otherwise it says nothing, and the
 * server still warns. `used` is how many times this turn the step was used here.
 */
export function freeStep(
  creature: Creature | null,
  key: string,
  turn: TurnOptions | undefined,
  used: number,
): boolean {
  const name = creature?.actions.find((a) => a.key === key && !a.hasAttack)?.name;
  const times = Math.max(
    0,
    ...(creature?.actions ?? [])
      .flatMap((a) => a.multiattack)
      .flatMap((r) => r.attacks)
      .filter((x) => x.name === name)
      .map((x) => x.count || 1),
  );
  const economy = turn?.economy;
  const otherTookIt =
    (economy?.attacksPerAction ?? 0) > 1 &&
    economy?.attacksLeft === 0 &&
    !turn?.attacks.some((a) => a.reason?.code === DisabledReasonCode.ATTACKS_USED);
  return used < times && !otherTookIt;
}

/** The Multiattack of the creature on turn, as the card follows it: the routines, the one picked and how far it went. */
export class MultiattackTurn {
  /** The routine the master picked, when the creature has a choice between several. */
  readonly routineIdx = signal(0);
  /** "Encerrar os ataques": the creature whose routine the master ended before its last attack; its action counts as used. */
  private readonly endedFor = signal('');
  readonly ended: Signal<boolean>;
  /** The picks by hand and the rolls sent this turn, by creature. */
  private readonly memory = new RoutineMemory();
  /** The attack of the next part of the routine; `''` with no routine, or with the routine done. */
  private readonly next: Signal<string>;
  /** The routines this NPC can make; none for a creature without one (the card is then as it was). */
  readonly routines: Signal<Routine[]>;
  readonly routine: Signal<Routine | null>;
  /** The attacks of the Attack action made this turn and of how many, from the count the server keeps. */
  readonly made: Signal<number>;
  readonly of: Signal<number>;
  /** The routine is done: its last attack was made, or the master ended it. */
  readonly routineDone: Signal<boolean>;
  /** Some of the routine was made and more may be: the action is under way, not used. */
  readonly underWay: Signal<boolean>;
  /** The "Ação" chip: its word and whether it reads as spent. */
  readonly actionChip: Signal<{ used: boolean; word: string }>;

  constructor(
    private readonly card: {
      readonly id: () => string;
      readonly block: () => Creature | null;
      readonly attacks: () => readonly Attack[];
      readonly economy: () =>
        { attacksPerAction: number; attacksLeft: number; attacksReplaced?: number } | undefined;
      readonly actionUsed: () => boolean;
      /** The attacks it made this round, newest first, from the log; `null` while the log is not read. */
      readonly logged: () => readonly LoggedAttack[] | null;
      readonly round: () => number;
      /** The attack the card shows, and what starts again when it moves to another. */
      readonly shown: WritableSignal<string>;
      readonly moved: () => void;
      /** The card's d20 fields: a read that arrives while one is typed does not move the attack it is for. */
      readonly dice: () => {
        readonly typing: boolean;
        readonly picker?: { text(): string; reset(): void };
        readonly multi?: { started(): boolean; reset(): void };
      };
    },
  ) {
    this.ended = computed(() => this.endedFor() === card.id());
    this.routines = computed(() => routinesOf(card.block(), card.attacks()));
    this.routine = computed(
      () => this.routines()[Math.min(this.routineIdx(), this.routines().length - 1)] ?? null,
    );
    const count = computed(() => routineCount(this.routine()?.total ?? 0, card.economy()));
    this.made = computed(() => count().made);
    this.of = computed(() => count().of);
    this.routineDone = computed(
      () => !!this.routine() && (this.ended() || this.made() >= this.of()),
    );
    this.next = computed(() => {
      const routine = this.routine();
      return routine && !this.routineDone()
        ? nextPartKey(routine.parts, this.memory.known(card.id(), card.logged() ?? [], this.made()))
        : '';
    });
    this.underWay = computed(() =>
      routineUnderWay(
        !!this.routine() && !this.routineDone(),
        this.made(),
        card.actionUsed(),
        card.economy()?.attacksLeft,
      ),
    );
    this.actionChip = computed(() =>
      actionChipOf(this.routine(), {
        underWay: this.underWay(),
        done: this.routineDone(),
        made: this.made(),
        of: this.of(),
        actionUsed: card.actionUsed(),
      }),
    );
  }

  /**
   * The attack to show, of the ones the card has: the hand's pick, else the routine's next (the one it shows while a d20
   * is typed), else the one it shows.
   */
  private choice(keys: readonly string[], shown: string): string {
    const { typing, picker, multi } = this.card.dice();
    const next = typing || picker?.text() || multi?.started() ? shown : this.next();
    const hand = this.memory.hand(this.card.id(), this.card.logged(), this.made());
    const wanted = [hand, next, shown];
    return wanted.find((k) => keys.includes(k)) ?? keys[0] ?? '';
  }

  pick(key: string): void {
    this.memory.pick(this.card.id(), key, this.card.logged());
  }

  /** What a roll sent now has to remember (`rolled`). */
  seen(): Seen {
    const lines = this.card.logged();
    return { lines: lines ?? [], logRead: lines !== null, made: this.made() };
  }

  /**
   * The creature `id` rolled an attack on the card: it may no longer be the one the card shows. A roll held for a reaction
   * is not made yet: the log and the count say when it is.
   */
  rolled(id: string, key: string, seen: Seen, roll?: { readonly heldForReaction: boolean }): void {
    if (!roll?.heldForReaction) {
      this.memory.rolled(id, key, seen);
    }
  }

  /** "Encerrar os ataques": the rest of the routine is not made; the action counts as used. */
  end(): void {
    this.endedFor.set(this.card.id());
  }

  /**
   * Keeps the card's attack on the routine, and starts it again on a new round (also with no attack counted and the action
   * free, after "Encerrar os ataques"). Called in an injection context.
   */
  follow(): void {
    const { id, round, attacks, shown, moved, dice } = this.card;
    onChange(round, () => this.memory.clear());
    // What was typed for one creature is not sent for another.
    onChange(id, () => {
      dice().picker?.reset();
      dice().multi?.reset();
    });
    effect(() => {
      const keys = attacks().map((a) => a.key);
      const key = this.choice(keys, shown());
      if (key !== shown()) {
        shown.set(key);
        moved();
      }
    });
    effect(() => {
      if (this.made() === 0 && !this.card.actionUsed() && untracked(() => this.ended())) {
        this.restart();
      }
    });
  }

  /** The routine starts again (a new turn, or an undo, which may have taken back a roll). */
  restart(): void {
    this.endedFor.set('');
    this.memory.forgetRolls();
  }
}
