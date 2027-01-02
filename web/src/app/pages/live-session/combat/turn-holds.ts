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
 * Why the player's own part cannot end (`own`, #1917) and the same for the end button on screen (`drawn`): on a
 * creature's own page it is the creatures', while they act. Call it in an injection context.
 */
export function turnHolds(ctx: HoldsContext): {
  readonly own: Signal<TurnHold | null>;
  readonly drawn: Signal<TurnHold | null>;
} {
  const of = (members: readonly Combatant[]) => {
    const e = ctx.encounter();
    if (!e || ctx.isMaster()) {
      return null;
    }
    const owed = owedDamages(e, ctx.options(), ctx.creatureOptions());
    return turnHold(owed, partIds(e, members), ctx.waiting());
  };
  const own = computed(() => {
    const me = ctx.own();
    return me && ctx.ownTurn() ? of([me]) : null;
  });
  const drawn = computed(() => {
    const tab = ctx.creatureTab();
    if (!tab || tab.command) {
      return own();
    }
    return tab.state === 'turn' ? of(tab.members) : null;
  });
  return { own, drawn };
}
