import { signal } from '@angular/core';

import { type Encounter, EncounterStatus } from '../../../gen/meurpg/play/v1/combat_pb';
import { article } from './combat-log';
import { isPlayer, turnBanner } from './combat-view';
import { listNames, npcGroupOf, npcPlural } from './joint-turn';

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

function turnOf(e: Encounter): Turn {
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

/** "Brisa", "o Goblin 1", "os Goblins". */
function toWhom(e: Encounter): string {
  const banner = turnBanner(e);
  const group = npcGroupOf(e, e.currentCombatantId);
  const plural = group && npcPlural(group.map((c) => c.label));
  if (plural) {
    return plural;
  }
  const members = banner.joint?.members ?? (banner.who ? [banner.who] : []);
  return listNames(
    members.map((c) =>
      isPlayer(c) ? c.label : `${article(c.label) === 'a' ? 'a' : 'o'} ${c.label}`,
    ),
  );
}

/**
 * What says the turn of the reader went back: it is now somebody's earlier in the order. A turn that was ended always goes
 * forward. A turn of the master's that the reader does not see has no place in the order, so only a round that went down
 * says it for certain: in the same round nothing is said.
 */
function backLine(before: Turn, e: Encounter): TurnLeftLine | null {
  if (e.round > before.round) {
    return null;
  }
  const earlier = e.round < before.round;
  if (e.masterTurn) {
    return earlier ? { lead: 'A vez voltou para o mestre.', rest: NEXT } : null;
  }
  const place = placeOf(e, turnOf(e).ids);
  const own = placeOf(e, before.ids);
  if (!earlier && (place < 0 || own < 0 || place >= own)) {
    return null;
  }
  const who = toWhom(e);
  return who ? { lead: `O mestre devolveu a vez para ${who}.`, rest: NEXT } : null;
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
    const now = turnOf(e);
    this.seen = now;
    if (!before || before.encounterId !== now.encounterId || now.mine) {
      this.line.set(null);
    } else if (before.round !== now.round || !before.ids.includes(now.currentId)) {
      this.line.set(before.mine ? backLine(before, e) : null);
    }
  }
}
