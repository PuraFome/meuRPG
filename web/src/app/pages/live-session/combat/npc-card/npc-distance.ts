import { type Signal, computed, effect, signal, untracked } from '@angular/core';

import type {
  AttackDistance,
  AttackDistanceOption,
  Combatant,
  TargetInReach,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import {
  type DistanceRow,
  distanceAttackOf,
  distanceRow,
  withDistance,
} from '../../../../core/combat/reach-mark';
import { meleeMarkLine } from './melee-mark';
import { NpcRollMode } from './npc-mode';

/** Without a map: how far the NPC card's target is (nm-05 state 1). Only the master reads this card. */
export class NpcDistance {
  private readonly picked = signal<AttackDistance | null>(null);
  /** The distance last drawn. */
  private drawn: AttackDistance | undefined;
  readonly row: Signal<DistanceRow | null>;
  /** The line of an attack that lists no distance: the roll marks the two. */
  readonly meleeMark: Signal<string>;
  /** The target as it is rolled from that distance: the mode, the sources and the critical of its entry. */
  readonly target: Signal<TargetInReach | null>;
  /** The line the roll buttons are described by: only one beyond the range. */
  readonly lineId = computed(() => (this.row()?.mark ? 'npc-distance' : ''));
  /** How the d20 rolls from there: the server's suggestion for the target and the master's choice (the player's dialog has the same). */
  readonly mode = new NpcRollMode(() => this.target());
  /** What the roll buttons are described by: the rule it breaks, and the line of a choice beyond the range. */
  readonly describedBy: Signal<string> = computed(() =>
    [this.from.ruleLineId(), this.lineId()].filter(Boolean).join(' '),
  );

  constructor(
    private readonly from: {
      readonly ruleLineId: () => string;
      readonly attack: () => Attack | null;
      readonly distances: () => readonly AttackDistanceOption[];
      readonly target: () => TargetInReach | null;
      /** Everyone in a fight without a map; `null` on a map. */
      readonly fight: () => readonly Combatant[] | null;
      readonly attacker: () => Combatant;
    },
  ) {
    this.row = computed(() => {
      const attack = from.attack();
      return attack
        ? distanceRow({
            distances: from.distances(),
            target: from.target(),
            attack: distanceAttackOf(attack),
            master: true,
            picked: this.picked(),
          })
        : null;
    });
    this.target = computed(() => {
      const target = from.target();
      return target ? withDistance(target, this.row()?.value) : null;
    });
    this.meleeMark = computed(() =>
      meleeMarkLine({
        fight: from.fight(),
        attack: from.attack(),
        distances: from.distances(),
        attacker: from.attacker(),
        target: from.target(),
      }),
    );
    effect(() => {
      const value = this.row()?.value;
      untracked(() => this.follow(value));
    });
  }

  /** Another distance, another suggestion. */
  pick(distance: AttackDistance): void {
    this.picked.set(distance);
    this.drawn = distance;
    this.mode.reset();
  }

  /** The fight changed the choice: a pick whose entry went is forgotten, and the mode is the new distance's. */
  private follow(value: AttackDistance | undefined): void {
    if (this.drawn === value) {
      return;
    }
    if (this.drawn !== undefined) {
      this.mode.reset();
    }
    this.drawn = value;
    if (this.picked() !== null && this.picked() !== value) {
      this.picked.set(null);
    }
  }

  /** A new attacker, attack or target opens its own choice. */
  reset(): void {
    this.drawn = undefined;
    this.mode.reset();
    this.picked.set(null);
  }
}
