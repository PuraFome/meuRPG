import { computed, inject, Injectable, signal, type Signal } from '@angular/core';

import type {
  Combatant,
  Encounter,
  GetTurnOptionsResponse,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { undecidedNames } from '../../../core/combat/feature-rider-text';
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
  /** The offers the server no longer counts (`FeatureRiderFlow.over`). */
  readonly over: () => ReadonlySet<string>;
}

/** What the end buttons' questions name as still to decide; the combat's view provides it and fills it. */
@Injectable()
export class Undecided {
  names: Signal<string> = signal('');
}

/** Who the end button on screen ends: the character, or, with a creature's tab open, the tab's; `null` for none. */
function ending(ctx: HoldsContext): readonly Combatant[] | null {
  const tab = ctx.creatureTab();
  const me = ctx.own();
  const own = me && ctx.ownTurn() && !ctx.isMaster() ? [me] : null;
  if (!tab) {
    return own;
  }
  // A commanded creature's page ends the owner's turn.
  return tab.command ? own : tab.state === 'turn' && !ctx.isMaster() ? tab.members : null;
}

/**
 * Why the end button on screen cannot end its part (#1917), and, in `Undecided`, the offers its question names. Call it
 * in an injection context.
 */
export function turnHolds(ctx: HoldsContext): Signal<TurnHold | null> {
  inject(Undecided).names = turnUndecided(ctx);
  return computed(() => {
    const e = ctx.encounter();
    const members = ending(ctx);
    if (!e || !members) {
      return null;
    }
    const owed = owedDamages(e, ctx.options(), ctx.creatureOptions());
    const held = turnHold(owed, partIds(e, members), ctx.waiting());
    return held && ctx.creatureTab() ? { ...held, button: false } : held;
  });
}

/** The offers still to decide of whom that button ends, as its question names them. */
function turnUndecided(ctx: HoldsContext): Signal<string> {
  return computed(() => {
    const e = ctx.encounter();
    const members = ending(ctx);
    return e && members ? undecidedNames(e, partIds(e, members), ctx.over()) : '';
  });
}
