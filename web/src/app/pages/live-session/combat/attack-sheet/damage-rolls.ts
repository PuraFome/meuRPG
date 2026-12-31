import type { CombatClient } from '../../../../core/combat/combat-client';
import type { DamageDie } from '../../../../core/combat/combat-client-types';
import { type TypedEntry, typedEntries } from '../../../../core/combat/typed-fields';
import { ActionKey } from '../../../../core/connect/idempotency';
import type { RollAnimator } from '../../../../shared/roll-overlay/roll-animator';
import { runBusy } from '../../../../shared/sheet/run-busy';
import type { AttackDamage } from './attack-damage';
import type { DamageActions } from './attack-damage-step';
import { damageShow } from './attack-sheet-view';
import type { AttackState } from './attack-state';
import { refuseSecond } from './second-refusal';
import { goneError } from '../../../../core/combat/gone-errors';
import { Code, ConnectError } from '@connectrpc/connect';

/**
 * The request of the damage of a hit (`RollDamage`) and what its answer does to the state the damage step reads: the combat goes to the
 * page's copy, the damage rolled is kept and the stage is done. One key for each way of rolling it, so a tap repeated after a lost answer
 * never rolls twice and a typed sum after a lost app roll is a new request. The attack sheet and the window of a readied attack (#938)
 * both roll their damage here; each says what a refusal reads like (`fail`). The second creature of a weapon cantrip goes in the
 * same request (#868).
 */
export class DamageRolls implements DamageActions {
  private readonly keys = new ActionKey();

  constructor(
    private readonly s: AttackState,
    private readonly damage: AttackDamage,
    private readonly host: {
      readonly api: Pick<CombatClient, 'attacks' | 'moves'>;
      readonly animator: Pick<RollAnimator, 'play'>;
      /** A refusal of the roll: the message the screen shows. */
      readonly fail: (err: unknown) => void;
    },
  ) {}

  async rollDamage(
    die: DamageDie | { readonly parts: true },
    typedParts?: readonly TypedEntry[],
    secondSum?: number,
  ): Promise<void> {
    const p = this.s.pending();
    if (!p || this.s.busy() || this.s.second.missing()) {
      return;
    }
    const who = this.s.second.creature();
    const second = this.s.second.send(secondSum);
    const { data } = this.s;
    await runBusy(
      this.s.busy,
      this.s.error,
      async () => {
        // With parts the answer is the whole choice, the extras marked (even none) and the sums typed.
        const choice =
          this.damage.parts().length > 0
            ? { extras: this.s.picks(), ...(typedParts ? { typedParts } : {}) }
            : undefined;
        const res = await this.host.api.attacks.rollDamage(
          data.campaignId,
          data.encounterId,
          p.id,
          die,
          this.keys.keyFor({ die, choice, second, redone: this.s.redone() || undefined }),
          choice,
          // Named only when a creature was picked: without one the request is the one it always was.
          ...(second ? ([second] as const) : []),
        );
        data.state.apply(res.encounter);
        this.s.damage.set(res.pending);
        const taken = who && res.cast.find((c) => c.targetId === who.combatantId);
        this.s.secondTaken.set(who && taken ? { label: who.label, pending: taken } : null);
        const show = damageShow(res.pending);
        if (show) {
          this.host.animator.play(show);
        }
        this.s.typing.set(false);
        this.s.stage.set('done');
      },
      (err) => {
        const fail = () =>
          ConnectError.from(err).code === Code.NotFound
            ? this.s.error.set(goneError('damage', err))
            : this.host.fail(err);
        return who ? refuseSecond(this.s, this.host.api, who, err, fail) : fail();
      },
    );
  }

  /** The sums typed for each damage type (or part that needs its own key), in the order of the fields. A Net with its extra left out has
   * no die to type: the sum of its dice is 0, which a table of physical dice takes too. */
  rollDamageParts(sums: number[]): Promise<void> {
    if (this.damage.parts().length === 0) {
      return this.rollDamage({ sum: sums[0] }, undefined, sums[1]);
    }
    const typed = this.damage.typed();
    // The second creature's field, when there is one, is the last.
    const second = sums[typed.length];
    if (typed.length === 0) {
      return this.rollDamage({ sum: 0 }, undefined, second);
    }
    return this.rollDamage(
      { parts: true },
      typedEntries(typed, sums.slice(0, typed.length)),
      second,
    );
  }

  /** The sum asked again after the master took an extra out of a group: that damage type alone. */
  rollAwaitedSum(sums: number[], typeKey: string): Promise<void> {
    return this.rollDamage({ parts: true }, [{ damageType: typeKey, sum: sums[0] }]);
  }
}
