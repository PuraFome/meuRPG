import { type Signal, computed, signal } from '@angular/core';

import type {
  AttackDistance,
  AttackDistanceOption,
  TargetInReach,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import {
  type DistanceRow,
  distanceAttackOf,
  distanceRow,
  withDistance,
} from '../../../../core/combat/reach-mark';
import { NpcRollMode } from './npc-mode';

/** Without a map: how far the NPC card's target is (nm-05 state 1). Only the master reads this card. */
export class NpcDistance {
  private readonly picked = signal<AttackDistance | null>(null);
  readonly row: Signal<DistanceRow | null>;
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
      /** Another distance was picked: it is another request. */
      readonly changed: () => void;
      readonly attack: () => Attack | null;
      readonly distances: () => readonly AttackDistanceOption[];
      readonly target: () => TargetInReach | null;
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
  }

  /** Another distance, another suggestion. */
  pick(distance: AttackDistance): void {
    this.picked.set(distance);
    this.mode.reset();
    this.from.changed();
  }

  /** A new attack or target opens its own choice. */
  reset(): void {
    this.mode.reset();
    this.picked.set(null);
  }
}
