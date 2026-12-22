import { type CombatLogEntry, JumpKind } from '../../../gen/meurpg/play/v1/combat_pb';
import { metersFixed, metersText } from '../units';

/** The lines of movement: a walk, a jump, a landing and the movement spent by number. */

/** Movement spent by number, in a combat without a map: "gastou 6,0 m de movimento". */
export function spentText(e: CombatLogEntry): string {
  // A crawl spends more than it covers: the line says what was spent, and why.
  if (e.moveCrawling && e.spentDft > 0) {
    return ` gastou ${metersFixed(e.spentDft / 10)} de movimento (rastejando)`;
  }
  const length = e.distanceDft > 0 ? metersFixed(e.distanceDft / 10) : metersFixed(e.distanceFt);
  return ` gastou ${length} de movimento`;
}

/** A move: "anda 3,0 m", "saltou 4,5 m" or "saltou 1,8 m para cima". A long jump that landed in
 * difficult terrain reminds the master (only he gets the flag) of the SRD's Acrobacia check: the app rolls nothing. */
export function movedText(e: CombatLogEntry): string {
  // It was in the air and came down where it stands, with no distance.
  if (e.landed) {
    return ' pousou';
  }
  if (e.jump === JumpKind.HIGH) {
    return ` saltou ${metersFixed((e.jumpHeightDft || e.distanceDft) / 10)} para cima`;
  }
  const length = e.distanceDft > 0 ? metersFixed(e.distanceDft / 10) : metersText(e.distanceFt);
  if (e.jump === JumpKind.LONG) {
    return ` saltou ${length}${e.jumpRunningStart ? ', com corrida' : ''}${e.moveDragging ? spentNote(e) : ''}${e.landingDifficult ? ' e caiu em terreno difícil. Acrobacia CD 10 ou cai Derrubado' : ''}`;
  }
  return ` anda ${length}${spentNote(e)}`;
}

/** What a walk, or a long jump that drags, spent when it is not the distance: ", gasta 6,2 m de movimento (terreno)". The reasons come from
 * the SRD: another creature's space, rubble, water without a swim speed and a climb without a climb speed each
 * cost extra ("terreno": the log does not tell them apart), a drag halves the speed and a prone creature crawls at
 * double the cost. Nothing when the walk spent what it went (or the event is old). */
function spentNote(e: CombatLogEntry): string {
  const distance = e.distanceDft > 0 ? e.distanceDft : e.distanceFt * 10;
  if (e.spentDft <= 0 || e.spentDft === distance) {
    return '';
  }
  const factor = (e.moveDragging ? 2 : 1) * (e.moveCrawling ? 2 : 1);
  const reasons: string[] = [];
  if (e.spentDft > distance * factor) {
    reasons.push('terreno');
  }
  if (e.moveDragging) {
    reasons.push('arrastando');
  }
  if (e.moveCrawling) {
    reasons.push('rastejando');
  }
  return `, gasta ${metersFixed(e.spentDft / 10)} de movimento${reasons.length > 0 ? ` (${reasons.join(', ')})` : ''}`;
}
