import { computed, signal } from '@angular/core';

import {
  choosable,
  inForce,
  isFlatDamage,
  withFigure,
} from '../../../../core/combat/attack-figures';
import { attackDetail } from '../../../../core/combat/combat-options';
import type { AttackState } from './attack-state';

/** An opportunity attack, and any reaction, reaches 5 ft: whatever range the weapon has when thrown. */
const REACTION_REACH_FT = 5;

/** The damage figure of the sheet's attack (#1034), the master's alone (an attack of a player has none), and what a
 * flat damage asks. */
export class SheetFigure {
  readonly kind;
  /** A master's damage with no die to roll (a stat block's flat figure): the number, else `null`. */
  readonly flat = computed(() => {
    const p = this.s.pending();
    const asked = this.s.stage() === 'damage' && this.s.data.master;
    return p && asked && isFlatDamage(p) ? p.bonus + p.criticalMax : null;
  });

  constructor(private readonly s: AttackState) {
    this.kind = signal(inForce(s.data.attack));
  }

  /** What rides on the roll; `undefined` for an attack with no figure to choose. */
  sent() {
    return choosable(this.s.data.attack).length ? this.kind() : undefined;
  }

  /** "Ação · +4 para acertar · 1d10 + 2 cortante · corpo a corpo", with the dice the roll will have. */
  detail(): string {
    const { data } = this.s;
    const attack = withFigure(data.attack, this.kind());
    if (data.catchWindowId) {
      return `Reação · ${attackDetail(attack)}`;
    }
    return data.asReaction
      ? `Reação · ${attackDetail({ ...attack, rangeFt: REACTION_REACH_FT, longRangeFt: 0 })}`
      : `${data.useExtraAction ? 'Ação extra' : 'Ação'} · ${attackDetail(attack)}`;
  }
}
