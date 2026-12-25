import { computed, effect, inject, signal, untracked } from '@angular/core';

import type { TargetInReach } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type Attack, DamageFigureKind } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatUndone } from '../../../../core/combat/combat-undone';
import { asThrown, figureGroup, inForce, withFigure } from '../../../../core/combat/attack-figures';

/** A choice not rolled with yet: `base` is the figure in force, and `undone` the undo count, when it was tapped. */
interface Tap {
  readonly kind: DamageFigureKind;
  readonly base: DamageFigureKind;
  readonly undone: number;
}

/**
 * The damage figure of the NPC card's attacks (#1034). A tap writes nothing: the choice goes with the roll, and without a
 * tap nothing is sent, so the server keeps its own. A tap lives until the roll that carries it is answered, or an undo,
 * or the server's figure changes: then it is dropped. A grip is one attack's tap; a size or a form is the creature's.
 */
export class NpcFigure {
  private readonly undone = inject(CombatUndone);
  private readonly taps = signal<ReadonlyMap<string, Tap>>(new Map());

  constructor(
    private readonly card: {
      readonly subjectId: () => string;
      readonly attacks: () => readonly Attack[];
      readonly attack: () => Attack | null;
      readonly target: () => TargetInReach | null | undefined;
    },
  ) {
    effect(() => {
      const count = this.undone.count();
      const attacks = this.card.attacks();
      const stale = [...this.taps()].filter(
        ([key, tap]) =>
          tap.undone !== count ||
          attacks.some((a) => this.keyOf(a) === key && inForce(a) !== tap.base),
      );
      if (stale.length) {
        untracked(() => this.drop(stale.map(([key]) => key)));
      }
    });
  }

  readonly kind = computed(() => {
    const a = this.card.attack();
    return a ? this.kindOf(a) : DamageFigureKind.UNSPECIFIED;
  });

  /** The chosen attack with the dice of the figure chosen for it. */
  readonly chosen = computed(() => {
    const a = this.card.attack();
    return a && withFigure(a, this.kindOf(a));
  });

  /** The chosen target is past the melee reach of a thrown attack. */
  readonly thrown = computed(() => this.card.target()?.thrownFigure ?? false);

  /** The rows say the dice each attack will roll: the chosen one's, at the chosen target. */
  readonly shown = computed(() => {
    const key = this.card.attack()?.key;
    return this.card.attacks().map((a) => {
      const figured = withFigure(a, this.kindOf(a));
      return a.key === key ? asThrown(figured, this.thrown()) : figured;
    });
  });

  /** The attacks of the one on turn, for the figure its damage says. */
  readonly own = computed(() => ({
    attackerId: this.card.subjectId(),
    attacks: this.card.attacks(),
  }));

  pick(kind: DamageFigureKind): void {
    const a = this.card.attack();
    if (a) {
      const tap = { kind, base: inForce(a), undone: this.undone.count() };
      this.taps.update((all) => new Map(all).set(this.keyOf(a), tap));
    }
  }

  /** What rides on the roll of `a`: the tap, else nothing. */
  sent(a: Attack): DamageFigureKind | undefined {
    return this.tapOf(a)?.kind;
  }

  /** Read before the roll is sent (the turn may move): what to call once it is answered. */
  answered(a: Attack): () => void {
    const key = this.keyOf(a);
    return () => this.drop([key]);
  }

  private kindOf(a: Attack): DamageFigureKind {
    return this.tapOf(a)?.kind ?? inForce(a);
  }

  private tapOf(a: Attack): Tap | undefined {
    const tap = figureGroup(a) ? this.taps().get(this.keyOf(a)) : undefined;
    return tap?.base === inForce(a) && tap.undone === this.undone.count() ? tap : undefined;
  }

  private keyOf(a: Attack): string {
    const group = figureGroup(a);
    return `${this.card.subjectId()}:${group === 'grip' ? a.key : group}`;
  }

  private drop(keys: readonly string[]): void {
    this.taps.update((all) => new Map([...all].filter(([key]) => !keys.includes(key))));
  }
}
