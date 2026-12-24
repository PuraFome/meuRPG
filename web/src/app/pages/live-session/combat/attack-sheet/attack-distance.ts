import { type Signal, computed } from '@angular/core';

import type { AttackDistance } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  type DistanceRow,
  distanceAttackOf,
  distanceRow,
} from '../../../../core/combat/reach-mark';
import type { AttackState } from './attack-state';

/** Without a map: the distance of the chosen target on the attack sheet (nm-04). None on an opportunity attack. */
export class AttackDistanceChoice {
  readonly row: Signal<DistanceRow | null>;
  /** The player's choice does not reach: neither button rolls. */
  readonly blocked = computed(() => !!this.row()?.refused);
  /** The buttons are described by the line when it says beyond, the master's too. */
  readonly describedBy = computed(() => (this.row()?.mark ? 'attack-distance' : ''));

  constructor(
    private readonly s: AttackState,
    /** Another distance, another suggestion: what was picked or asked for the old one goes. */
    private readonly changed: () => void,
  ) {
    const { data } = s;
    this.row = computed(() =>
      data.opportunity
        ? null
        : distanceRow({
            distances: data.distances ?? [],
            target: data.targets.find((t) => t.combatantId === s.targetId()),
            attack: distanceAttackOf(data.attack),
            master: !!data.master,
            picked: s.distance(),
          }),
    );
  }

  pick(distance: AttackDistance): void {
    this.s.distance.set(distance);
    this.s.error.set('');
    this.changed();
  }
}
