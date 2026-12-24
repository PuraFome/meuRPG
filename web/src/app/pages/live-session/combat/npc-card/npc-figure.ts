import { computed, inject, signal } from '@angular/core';

import { type Attack, DamageFigureKind } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatUndone } from '../../../../core/combat/combat-undone';
import { choosable, inForce, withFigure } from '../../../../core/combat/attack-figures';

/** The damage figure of the NPC card's chosen attack (#1034). A tap writes nothing: the choice goes with the roll. */
export class NpcFigure {
  private readonly undone = inject(CombatUndone);
  /** The tap not rolled with yet. `base` is the figure in force then: once the server says another, the tap is old. */
  private readonly tapped = signal<{
    readonly key: string;
    readonly kind: DamageFigureKind;
    readonly base: DamageFigureKind;
  } | null>(null);

  constructor(
    private readonly card: {
      readonly subjectId: () => string;
      readonly attacks: () => readonly Attack[];
      readonly attack: () => Attack | null;
      /** The choice changed: the next request is another one. */
      readonly tapped: () => void;
    },
  ) {}

  readonly kind = computed(() => {
    const a = this.card.attack();
    if (!a) {
      return DamageFigureKind.UNSPECIFIED;
    }
    const tap = this.tapped();
    const now = inForce(a);
    return tap?.key === this.keyOf(a) && tap.base === now ? tap.kind : now;
  });

  /** The rows say the dice each attack will roll. */
  readonly shown = computed(() => {
    const key = this.card.attack()?.key;
    return this.card.attacks().map((a) => withFigure(a, a.key === key ? this.kind() : inForce(a)));
  });

  /** The attacks of the one on turn, for the figure its damage says. */
  readonly own = computed(() => ({
    attackerId: this.card.subjectId(),
    attacks: this.card.attacks(),
  }));

  pick(kind: DamageFigureKind): void {
    const a = this.card.attack();
    if (a) {
      this.tapped.set({ key: this.keyOf(a), kind, base: inForce(a) });
      this.card.tapped();
    }
  }

  /** A tap is the combatant's, and "Desfazer" drops it: after either, the card starts from the server's figure. */
  private keyOf(a: Attack): string {
    return `${this.card.subjectId()}:${this.undone.count()}:${a.key}`;
  }

  /** What rides on the roll; `undefined` for an attack with no figure to choose. */
  sent(a: Attack): DamageFigureKind | undefined {
    return choosable(a).length ? this.kind() : undefined;
  }
}
