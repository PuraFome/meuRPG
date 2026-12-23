import {
  type Combatant,
  CombatantKind,
  type Encounter,
  EncounterStatus,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { currentCombatant } from '../../../core/combat/combat-view';
import { acts } from '../../../core/combat/joint-turn';
import { ofThe } from '../../../core/combat/move-plan';

/** What decides whose moves are asked of the server. */
export interface MoveSubjectInputs {
  readonly encounter: Encounter | null;
  readonly isMaster: boolean;
  /** The "Mover" page is open for this one, on its turn. */
  readonly mover: Combatant | null;
  readonly moving: boolean;
  readonly moverActs: boolean;
  readonly reachOn: boolean;
}

/**
 * A creature the master's drag is paid for now, as the server's `paysItsWay` says (acting this turn, on the map, owned by no
 * player), that has a fly speed: it may have a way to choose.
 */
export function paidFlyer(e: Encounter, c: Combatant): boolean {
  const owned =
    !!c.ownerCharacterId &&
    !e.combatants.some((o) => o.characterId === c.ownerCharacterId && o.kind === CombatantKind.NPC);
  return c.placed && c.speedFlyFt > 0 && c.kind !== CombatantKind.PLAYER && !owned && acts(e, c);
}

/**
 * Whose `GetMoveOptions` is read: the player's own on the "Mover" page; for the master the character he acts for on that page,
 * else the creature on turn with the reach on, or one whose drag is paid and that flies (its choice needs the two numbers
 * with the reach off too).
 */
export function moveSubject(i: MoveSubjectInputs): string | null {
  const e = i.encounter;
  if (!e || e.status !== EncounterStatus.ACTIVE) {
    return null;
  }
  const page = i.moving && i.moverActs && i.mover?.placed ? i.mover.id : null;
  if (!i.isMaster || page) {
    return page;
  }
  const who = currentCombatant(e);
  return who?.placed && (i.reachOn || paidFlyer(e, who)) ? who.id : null;
}

/** The master's "Alcance de ..." switch, for the creature on turn that has a square. */
export function reachSwitchOf(e: Encounter | null, isMaster: boolean, on: boolean) {
  const who = e ? currentCombatant(e) : null;
  return isMaster && who?.placed ? { name: ofThe([who.label]), on } : null;
}
