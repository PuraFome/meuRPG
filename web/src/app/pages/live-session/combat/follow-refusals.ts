import { effect, type Signal, untracked, type WritableSignal } from '@angular/core';

import type { Encounter, GetTurnOptionsResponse } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatCalls } from '../../../core/combat/combat-calls';
import { owedDamages } from '../../../core/combat/owed-damage';

/** What the life of a refusal reads of the screen. */
export interface RefusalsContext {
  readonly calls: CombatCalls;
  readonly encounter: () => Encounter | null;
  readonly isMaster: () => boolean;
  /** What the master's bar says waits of a damage, or nothing. */
  readonly due: () => unknown;
  readonly options: () => GetTurnOptionsResponse | null;
  readonly creatureOptions: () => ReadonlyMap<string, GetTurnOptionsResponse>;
  /** The player's own roll of damage that waits. */
  readonly ownPendingRoll: () => unknown;
  /** The turn's options are read: a damage they do not show does not wait. */
  readonly optionsRead: () => boolean;
  /** The end button on screen says why the turn cannot end. */
  readonly reasonStands: () => boolean;
  /** The copies of a refusal: the initiative card's and the "Mover" page's. */
  readonly cardRefusal: WritableSignal<string>;
  readonly moveError: Signal<string> & { set(value: string): void };
}

/** Some damage waits on this page: the master's bar says it, or the player's notices and "Rolar dano". `null`: unknown. */
function damageWaits(ctx: RefusalsContext): boolean | null {
  const e = ctx.encounter();
  const waits =
    !e || ctx.isMaster()
      ? !!ctx.due()
      : owedDamages(e, ctx.options(), ctx.creatureOptions()).length > 0 || !!ctx.ownPendingRoll();
  return waits || (ctx.optionsRead() ? false : null);
}

/** A refusal of the past leaves the page (`CombatCalls.follow`), with its copies. Call it in an injection context. */
export function followRefusals(ctx: RefusalsContext): void {
  effect(() => {
    const gone = ctx.calls.follow(damageWaits(ctx), ctx.reasonStands());
    if (gone !== null) {
      untracked(() => {
        ctx.cardRefusal.set('');
        if (ctx.moveError() === gone) {
          ctx.moveError.set('');
        }
      });
    }
  });
}
