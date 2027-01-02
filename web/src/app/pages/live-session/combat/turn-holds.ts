import { computed, type Signal } from '@angular/core';

import type {
  Combatant,
  Encounter,
  GetTurnOptionsResponse,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import type { MineTab } from '../../../core/combat/mine';
import { owedDamages } from '../../../core/combat/owed-damage';
import { partIds, type TurnHold, turnHold } from '../../../core/combat/turn-hold';

/** What the reasons read of the screen. */
export interface HoldsContext {
  readonly encounter: () => Encounter | null;
  readonly isMaster: () => boolean;
  readonly own: () => Combatant | null | undefined;
  /** The player's turn, on its feet: its own end button is on the page. */
  readonly ownTurn: () => boolean;
  readonly creatureTab: () => MineTab | null | undefined;
  readonly options: () => GetTurnOptionsResponse | null;
  readonly creatureOptions: () => ReadonlyMap<string, GetTurnOptionsResponse>;
  readonly waiting: () => { readonly title: string; readonly detail: string } | null;
}

/**
 * Why the end button on screen cannot end its part (#1917): the character's own, or, with a creature's tab open, the
 * tab's. Call it in an injection context.
 */
export function turnHolds(ctx: HoldsContext): Signal<TurnHold | null> {
  const of = (members: readonly Combatant[] | null) => {
    const e = ctx.encounter();
    if (!e || !members || ctx.isMaster()) {
      return null;
    }
    const owed = owedDamages(e, ctx.options(), ctx.creatureOptions());
    return turnHold(owed, partIds(e, members), ctx.waiting());
  };
  return computed(() => {
    const tab = ctx.creatureTab();
    const me = ctx.own();
    const own = me && ctx.ownTurn() ? [me] : null;
    if (!tab) {
      return of(own);
    }
    // A commanded creature's page ends the owner's turn.
    const held = of(tab.command ? own : tab.state === 'turn' ? tab.members : null);
    return held && { ...held, button: false };
  });
}
