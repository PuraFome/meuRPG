import {
  type Combatant,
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

function turnNow(e: Encounter): Turn {
  const who = [e.currentCombatantId, ...e.turnGroupIds].filter((id) => id !== '');
  return { round: e.round, who: [...new Set(who)] };
}

/** One turn: the same round and a combatant of one in the other (each acts once in a round). */
function sameTurn(a: Turn, b: Turn): boolean {
  return a.round === b.round && a.who.some((id) => b.who.includes(id));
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
  const turn = line.effect?.reason === 'zone_end' ? passed : began;
  const atEdge = line.effect?.reason === 'zone_end' || line.effect?.reason === 'zone_start';
  return (
    line.kind === CombatLogKind.EFFECT &&
    atEdge &&
    line.round === turn.round &&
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
  private dismissed = false;

  read(e: Encounter, entries: readonly CombatLogEntry[]): readonly CombatLogEntry[] {
    if (e.id !== this.combat) {
      this.combat = e.id;
      this.passed = this.began = null;
      this.dismissed = false;
    }
    if (e.status !== EncounterStatus.ACTIVE) {
      return [];
    }
    this.follow(e);
    const { passed, began } = this;
    if (!passed || !began || this.dismissed) {
      return [];
    }
    const theirs = new Set(e.combatants.filter(isTheMasters).map((c) => c.id));
    // The log lists the latest first: what passed is said before what began.
    return entries.filter((l) => theirs.has(l.targetId) && ofChange(l, passed, began)).reverse();
  }

  /** Touched: nothing more is said of this change. */
  dismiss(): void {
    this.dismissed = true;
  }

  private follow(e: Encounter): void {
    const now = turnNow(e);
    const { began } = this;
    // A turn held for a save has nobody on it: it is no turn, and what was said stays.
    if (now.who.length === 0) {
      return;
    }
    if (began && sameTurn(now, began)) {
      this.began = { round: now.round, who: [...new Set([...began.who, ...now.who])] };
      return;
    }
    this.passed = began && !goesBack(e, now, began) ? began : null;
    this.began = now;
    this.dismissed = false;
  }
}

function isTheMasters(c: Combatant): boolean {
  return c.kind === CombatantKind.NPC;
}
