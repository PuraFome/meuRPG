import {
  type Combatant,
  CombatantKind,
  type CombatLogEntry,
  type Encounter,
  HitRiderKind,
  HitRiderChoice,
  HitRiderLogResult,
  type HitRiderOffer,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { listWithE } from '../creatures/bestiary-format';
import { abilityName } from '../effects/ability-choice';
import { dcLabel } from '../format/save-dc';
import { metersText } from '../units';
import { pushText } from './combat-log-words';

/** The words of the push or the pull a feature offers on a hit (#869). */

export function isPull(o: HitRiderOffer): boolean {
  return o.choice === HitRiderChoice.PULL;
}

/**
 * Who answers an offer, as the card says it: the player's name when the master looks at the offer of an attacker a player
 * owns (a character, or a creature of one), or `''` on the card of whoever answers (the attacker's own player, and the
 * master for his own NPC). It follows the server, which asks who owns the attacker.
 */
export function decidedBy(
  attacker: Combatant | undefined,
  combatants: readonly Combatant[],
  master: boolean,
): string {
  if (!master || !attacker) {
    return '';
  }
  if (attacker.kind === CombatantKind.PLAYER) {
    return attacker.label;
  }
  if (!attacker.ownerCharacterId) {
    return '';
  }
  const owner = combatants.find(
    (c) => c.kind === CombatantKind.PLAYER && c.characterId === attacker.ownerCharacterId,
  );
  return owner?.label ?? 'O jogador';
}

/** The riders an attacker still has to decide on, each name once: "Explosão Repulsiva e Puxão Sombrio", or `''`. */
export function leftToDecide(e: Encounter | null | undefined, attackerId: string): string {
  const names = (e?.hitRiders ?? [])
    .filter((o) => o.kind === HitRiderKind.FEATURE && o.attackerId === attackerId)
    .map((o) => o.actionNamePt);
  return listWithE([...new Set(names)]);
}

/** What the card says it does. With no map the master places the creature; with a save, the DC is said only when sent. */
export function riderSentence(o: HitRiderOffer, noMap: boolean, from = ''): string {
  if (noMap) {
    return 'O combate não tem mapa: o mestre posiciona a criatura.';
  }
  if (o.saveAbility) {
    const dc = o.saveDc > 0 ? ` ${dcLabel(o.saveDc)}` : '';
    const moved = isPull(o) ? 'puxado' : 'empurrado';
    return `Teste de ${abilityName(o.saveAbility, '')}${dc}. Se falhar, é ${moved} até ${metersText(o.maxFt)}.`;
  }
  return isPull(o)
    ? `Puxa em linha reta, na ${from ? `direção de ${from}` : 'sua direção'}.`
    : `Empurra em linha reta, para longe de ${from || 'você'}.`;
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
  const moved = pushText(r) || 'não saiu do lugar';
  const feature = r.sourceNamePt || name;
  if (r.result === HitRiderLogResult.SAVED) {
    return `${feature}: ${target} passou no teste e não saiu do lugar.`;
  }
  return r.result === HitRiderLogResult.FAILED
    ? `${feature}: ${target} falhou no teste; ${moved}.`
    : `${target}: ${moved}.`;
}
