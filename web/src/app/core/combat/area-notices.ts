import {
  CombatantKind,
  type CombatLogEntry,
  CombatLogKind,
  type Encounter,
  EncounterStatus,
} from '../../../gen/meurpg/play/v1/combat_pb';

interface Turn {
  readonly round: number;
  /** Every combatant seen on this turn: the group of a joint turn arrives, grows and shrinks inside it. */
  readonly who: readonly string[];
}

/** Where a turn stands in the order of the fight; `-1` when none of it is in the fight any more. */
function placeOf(e: Encounter, turn: Turn): number {
  return e.combatants.findIndex((c) => turn.who.includes(c.id));
}

/** Whether `now` comes before `before` in the fight: the turn was undone, however many times. */
function goesBack(e: Encounter, now: Turn, before: Turn): boolean {
  if (now.round !== before.round) {
    return now.round < before.round;
  }
  return placeOf(e, now) < placeOf(e, before);
}

/** A line of an area at the end of a turn that passed or at the start of the one that began. */
function ofChange(line: CombatLogEntry, passed: Turn, began: Turn): boolean {
  const reason = line.effect?.reason;
  const turn = reason === 'zone_end' ? passed : reason === 'zone_start' ? began : null;
  return (
    line.kind === CombatLogKind.EFFECT &&
    line.round === turn?.round &&
    turn.who.includes(line.targetId)
  );
}

/**
 * Which lines of the log say what an area did at the last change of turn, to the creatures of the master (#1977). A line is
 * matched by whose turn and which round it belongs to, so the log and the combat may arrive in either order. Nothing is told
 * of the turn the page first read (a reload retells nothing), and going back in the order (an undo) tells nothing.
 */
export class AreaNotices {
  private combat = '';
  private passed: Turn | null = null;
  private began: Turn | null = null;

  read(e: Encounter, entries: readonly CombatLogEntry[]): readonly CombatLogEntry[] {
    if (e.id !== this.combat) {
      this.combat = e.id;
      this.began = null;
    }
    if (e.status !== EncounterStatus.ACTIVE) {
      return [];
    }
    this.follow(e);
    const { passed, began } = this;
    if (!passed || !began) {
      return [];
    }
    const theirs = new Set(
      e.combatants.filter((c) => c.kind === CombatantKind.NPC).map((c) => c.id),
    );
    // The log lists the latest first: what passed is said before what began.
    return entries.filter((l) => theirs.has(l.targetId) && ofChange(l, passed, began)).reverse();
  }

  /** Touched: nothing more is said of this change. */
  dismiss(): void {
    this.passed = null;
  }

  private follow(e: Encounter): void {
    const who = [e.currentCombatantId, ...e.turnGroupIds].filter((id) => id !== '');
    // A turn held for a save has nobody on it: it is no turn, and what was said stays.
    if (who.length === 0) {
      return;
    }
    const { began } = this;
    // One turn: the same round and a combatant of one in the other (each acts once in a round).
    if (began?.round === e.round && began.who.some((id) => who.includes(id))) {
      this.began = { round: e.round, who: [...new Set([...began.who, ...who])] };
      return;
    }
    const now = { round: e.round, who };
    this.passed = began && !goesBack(e, now, began) ? began : null;
    this.began = now;
  }
}
