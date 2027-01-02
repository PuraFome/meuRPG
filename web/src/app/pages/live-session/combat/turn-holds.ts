import { DestroyRef, computed, inject, Injectable, signal, type Signal } from '@angular/core';

import type {
  Combatant,
  Encounter,
  GetTurnOptionsResponse,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatCalls } from '../../../core/combat/combat-calls';
import { ownEffectSaveWindow } from '../../../core/combat/die-first';
import { undecidedNames } from '../../../core/combat/feature-rider-text';
import type { MineTab } from '../../../core/combat/mine';
import { owedDamages } from '../../../core/combat/owed-damage';
import { partIds, type TurnHold, turnHold } from '../../../core/combat/turn-hold';
import { heldOfferOf } from '../../../core/held-rolls/held-roll-offer';

/** What the reasons read of the screen. */
export interface HoldsContext {
  readonly encounter: () => Encounter | null;
  readonly isMaster: () => boolean;
  /** The player's character on its own turn and on its feet: its end button is on the page. */
  readonly own: () => Combatant | null | undefined;
  readonly creatureTab: () => MineTab | null | undefined;
  readonly options: () => GetTurnOptionsResponse | null;
  readonly creatureOptions: () => ReadonlyMap<string, GetTurnOptionsResponse>;
  readonly waiting: () => { readonly title: string; readonly detail: string } | null;
  /** The offers the server no longer counts (`FeatureRiderFlow.over`). */
  readonly over: () => ReadonlySet<string>;
  /** A contest waits for the player's answer or choice. */
  readonly contest: () => boolean;
  readonly calls: CombatCalls;
}

/** What the end buttons' questions name as still to decide, and what their own refused end said; the combat's view
 * provides it and fills it. `buttons` is how many of them stand on the screen. */
@Injectable()
export class Undecided {
  names: Signal<string> = signal('');
  refused: Signal<string> = signal('');
  readonly buttons = signal(0);
  /** An end button calls it as it is made, and counts while it stands. */
  stands(): void {
    this.buttons.update((n) => n + 1);
    inject(DestroyRef).onDestroy(() => this.buttons.update((n) => n - 1));
  }
}

/** Whose end the button on screen asks for: a creature's page ends its tab's; every other, the character's. */
export const endKey = (tab: MineTab | null | undefined): string =>
  tab && !tab.command ? tab.members.map((m) => m.id).join() : 'own';

/** The player's own question that holds the end of `ids`, in its words, or `''`: a contest or a saving throw holds the
 * whole turn, a held roll the part of whom rolled. */
function ownQuestion(e: Encounter, ids: ReadonlySet<string>, contest: boolean): string {
  const rolled = () => e.combatants.some((c) => ids.has(c.id) && heldOfferOf(c));
  return contest
    ? 'Uma disputa espera a sua resposta.'
    : ownEffectSaveWindow(e)
      ? 'O teste de resistência do fim do turno espera a sua rolagem.'
      : rolled()
        ? 'A sua rolagem espera a sua resposta.'
        : '';
}

/** Who the end button on screen ends: the character, or, with a creature's tab open, the tab's; `null` for none. */
function ending(ctx: HoldsContext): readonly Combatant[] | null {
  const tab = ctx.creatureTab();
  const me = ctx.own();
  const own = me && !ctx.isMaster() ? [me] : null;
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
  const shared = inject(Undecided);
  shared.names = computed(() => {
    const e = ctx.encounter();
    const members = ending(ctx);
    return e && members ? undecidedNames(e, partIds(e, members), ctx.over()) : '';
  });
  shared.refused = computed(() =>
    shared.buttons() && ctx.calls.endOf() === endKey(ctx.creatureTab()) ? ctx.calls.error() : '',
  );
  return computed(() => {
    const e = ctx.encounter();
    const members = ending(ctx);
    if (!e || !members) {
      return null;
    }
    const owed = owedDamages(e, ctx.options(), ctx.creatureOptions());
    const ids = partIds(e, members);
    const held = turnHold(owed, ids, ctx.waiting(), ownQuestion(e, ids, ctx.contest()));
    return held && ctx.creatureTab() ? { ...held, button: false } : held;
  });
}
