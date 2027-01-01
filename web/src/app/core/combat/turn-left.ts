import { signal } from '@angular/core';

import { type Encounter, EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { turnBanner } from './combat-view';
import { turnMembers, turnName, turnsFrom } from './joint-turn';

/** The two sentences of a turn that went back: who has it now, and what comes next. */
export interface TurnLeftLine {
  readonly lead: string;
  readonly rest: string;
}

const NEXT = 'A sua vem em seguida.';

/** The turn on screen: its round, whose it is (every member of a joint turn) and whether the reader may act in it. */
interface Turn {
  readonly encounterId: string;
  readonly round: number;
  readonly currentId: string;
  readonly ids: readonly string[];
  readonly mine: boolean;
}

export function turnSeen(e: Encounter): Turn {
  const ids = [e.currentCombatantId, ...e.turnGroupIds].filter((id) => !!id);
  return {
    encounterId: e.id,
    round: e.round,
    currentId: e.currentCombatantId,
    ids,
    mine: turnBanner(e).mine,
  };
}

/** Where a turn stands in the order: the first of its members; -1 when the reader sees none of them. */
function placeOf(e: Encounter, ids: readonly string[]): number {
  return e.combatants.findIndex((c) => ids.includes(c.id));
}

/**
 * Whether the turn on screen comes before `before` in the order: an undo, never a turn that was ended. A turn of the
 * master's that the reader does not see has no place in the order, so only a round that went down says it for certain.
 */
export function wentBack(before: Turn, e: Encounter): boolean {
  if (e.round !== before.round) {
    return e.round < before.round;
  }
  if (e.masterTurn) {
    return false;
  }
  const place = placeOf(e, turnSeen(e).ids);
  const own = placeOf(e, before.ids);
  return place >= 0 && own >= 0 && place < own;
}

/** What says the turn of the reader went back: it is now somebody's earlier in the order. */
function backLine(before: Turn, e: Encounter): TurnLeftLine | null {
  if (!wentBack(before, e)) {
    return null;
  }
  if (e.masterTurn) {
    return { lead: 'A vez voltou para o mestre.', rest: NEXT };
  }
  // Who has the turn; the members as they stand when all of them are down, none when the reader sees nobody.
  const standing = turnsFrom(e)[0] ?? [];
  const who = standing.length > 0 ? standing : turnMembers(e);
  return who.length > 0
    ? { lead: `O mestre devolveu a vez para ${turnName(e, who, true)}.`, rest: NEXT }
    : null;
}

/**
 * Whether two reads are of one turn. A named combatant may change inside its joint turn (one member ends their part);
 * with none named (the master's turn, a group of NPCs) the turn is its members.
 */
export function sameTurn(before: Turn, now: Turn): boolean {
  if (before.round !== now.round) {
    return false;
  }
  return now.currentId
    ? before.ids.includes(now.currentId)
    : !before.currentId && before.ids.join() === now.ids.join();
}

/** Follows the turns of the combat on screen (`CombatState`). It lives with the page: a reload says nothing. */
export class TurnLeft {
  readonly line = signal<TurnLeftLine | null>(null);
  private seen: Turn | null = null;

  follow(e: Encounter | null): void {
    if (!e || e.status !== EncounterStatus.ACTIVE) {
      this.seen = null;
      this.line.set(null);
      return;
    }
    const before = this.seen;
    const now = turnSeen(e);
    this.seen = now;
    if (!before || before.encounterId !== now.encounterId || now.mine) {
      this.line.set(null);
    } else if (!sameTurn(before, now)) {
      this.line.set(before.mine ? backLine(before, e) : null);
    }
  }
}
