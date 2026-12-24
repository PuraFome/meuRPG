import { type Signal, computed, effect, untracked } from '@angular/core';

import type { AttackDistance } from '../../../../../gen/meurpg/play/v1/combat_pb';
import {
  type DistanceRow,
  distanceAttackOf,
  distanceRow,
} from '../../../../core/combat/reach-mark';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { AttackState } from './attack-state';

/** Without a map: the distance of the chosen target on the attack sheet (nm-04). None on a reaction, the familiar's apart. */
export class AttackDistanceChoice {
  readonly row: Signal<DistanceRow | null>;
  /** The player's choice does not reach: neither button rolls. */
  readonly blocked = computed(() => !!this.row()?.refused);
  /** The buttons are described by the line when it says beyond, the master's too. */
  readonly describedBy = computed(() => (this.row()?.mark ? 'attack-distance' : ''));

  /** The distance last drawn, and for whom. */
  private drawn: { readonly target: string | null; readonly value?: AttackDistance } = {
    target: null,
  };

  private readonly s: AttackState;

  constructor(
    /** The sheet's figure: its attack with the figure chosen says the dice of the line. */
    figure: { readonly s: AttackState; readonly chosen: () => Attack },
    /** Another distance, another suggestion: what was picked or asked for the old one goes. */
    private readonly changed: () => void,
  ) {
    const s = (this.s = figure.s);
    const { data } = s;
    this.row = computed(() => {
      const { targets, distances } = s.far();
      return data.opportunity || (data.asReaction && !data.givenUpAttack)
        ? null
        : distanceRow({
            distances,
            target: targets.find((t) => t.combatantId === s.targetId()),
            attack: distanceAttackOf(data.attack),
            master: !!data.master,
            picked: s.distance(),
            figured: figure.chosen(),
          });
    });
    effect(() => {
      const value = this.row()?.value;
      const target = s.targetId();
      untracked(() => this.follow(target, value));
    });
  }

  pick(distance: AttackDistance): void {
    this.s.distance.set(distance);
    this.drawn = { target: this.s.targetId(), value: distance };
    this.s.error.set('');
    this.changed();
  }

  /** The fight changed the choice under the person: a pick whose entry went is forgotten, and what hung on the old one goes. */
  private follow(target: string | null, value: AttackDistance | undefined): void {
    const before = this.drawn;
    this.drawn = { target, value };
    if (before.target !== target || before.value === value) {
      return;
    }
    if (this.s.distance() !== null && this.s.distance() !== value) {
      this.s.distance.set(null);
    }
    this.changed();
  }
}
