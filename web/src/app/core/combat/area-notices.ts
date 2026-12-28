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
  /** The combatants on turn: the group of a joint turn, else one. */
  readonly who: readonly string[];
  readonly key: string;
}

function turnNow(e: Encounter): Turn {
  const who = e.turnGroupIds.length > 1 ? [...e.turnGroupIds].sort() : [e.currentCombatantId];
  return { round: e.round, who, key: `${e.round}:${who.join()}` };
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
 * of the turn the page first read (a reload retells nothing), and going back to the turn before (an undo) tells nothing.
 */
export class AreaNotices {
  private combat = '';
  private passed: Turn | null = null;
  private began: Turn | null = null;
  private dismissed = '';

  read(e: Encounter, entries: readonly CombatLogEntry[]): readonly CombatLogEntry[] {
    if (e.id !== this.combat) {
      this.combat = e.id;
      this.passed = this.began = null;
      this.dismissed = '';
    }
    if (e.status !== EncounterStatus.ACTIVE) {
      return [];
    }
    this.follow(turnNow(e));
    const { passed, began } = this;
    if (!passed || !began || this.dismissed === began.key) {
      return [];
    }
    const theirs = new Set(e.combatants.filter(isTheMasters).map((c) => c.id));
    // The log lists the latest first: what passed is said before what began.
    return entries.filter((l) => theirs.has(l.targetId) && ofChange(l, passed, began)).reverse();
  }

  /** Touched: nothing more is said of this change. */
  dismiss(): void {
    this.dismissed = this.began?.key ?? '';
  }

  private follow(now: Turn): void {
    if (now.key === this.began?.key) {
      return;
    }
    const undone = now.key === this.passed?.key;
    this.passed = undone ? null : this.began;
    this.began = now;
    this.dismissed = '';
  }
}

function isTheMasters(c: Combatant): boolean {
  return c.kind === CombatantKind.NPC;
}
