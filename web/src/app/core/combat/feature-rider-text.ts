import {
  type CombatLogEntry,
  HitRiderChoice,
  HitRiderLogResult,
  type HitRiderOffer,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { abilityName } from '../effects/ability-choice';
import { dcLabel } from '../format/save-dc';
import { metersText } from '../units';
import { pushText } from './combat-log-words';

/** The words of the push or the pull a feature offers on a hit (#869). */

export function isPull(o: HitRiderOffer): boolean {
  return o.choice === HitRiderChoice.PULL;
}

/** What the card says it does. With no map the master places the creature; with a save, the DC is said only when sent. */
export function riderSentence(o: HitRiderOffer, noMap: boolean): string {
  if (noMap) {
    return 'O combate não tem mapa: o mestre posiciona a criatura.';
  }
  if (o.saveAbility) {
    const dc = o.saveDc > 0 ? ` ${dcLabel(o.saveDc)}` : '';
    const moved = isPull(o) ? 'puxado' : 'empurrado';
    return `Teste de ${abilityName(o.saveAbility, '')}${dc}. Se falhar, é ${moved} até ${metersText(o.maxFt)}.`;
  }
  return isPull(o)
    ? 'Puxa em linha reta, na sua direção.'
    : 'Empurra em linha reta, para longe de você.';
}

/** "Empurrar 3 m", "Tentar puxar 1,5 m", or the verb alone with no map. */
export function riderButton(o: HitRiderOffer, feet: number, noMap: boolean): string {
  const verb = isPull(o) ? 'Puxar' : 'Empurrar';
  const said = o.saveAbility ? `Tentar ${verb.toLowerCase()}` : verb;
  return noMap ? said : `${said} ${metersText(feet)}`;
}

/** The note after the player's own answer, from the line of the log; `''` for a refusal. */
export function riderNote(entry: CombatLogEntry, name: string): string {
  const r = entry.hitRider;
  if (!r || r.choice === HitRiderChoice.DECLINE) {
    return '';
  }
  const target = entry.targetLabel || 'alguém';
  return r.result === HitRiderLogResult.SAVED
    ? `${r.sourceNamePt || name}: ${target} passou no teste e não saiu do lugar.`
    : `${target}: ${pushText(r) || 'não saiu do lugar'}.`;
}
