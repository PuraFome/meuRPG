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
import { metersText, SQUARE_FT } from '../units';
import { pushText } from './combat-log-words';
import { ofThe } from './move-plan';

/** The words of what a feature offers on a hit: a push, a pull or a lasting effect (#869). */

export function isPull(o: HitRiderOffer): boolean {
  return o.choice === HitRiderChoice.PULL;
}

/** Whether the offer is a lasting effect (APPLY), which moves nothing. */
export function isEffect(o: HitRiderOffer): boolean {
  return o.choice === HitRiderChoice.APPLY;
}

/** What `decidedBy` says of a player it cannot name. */
export const UNNAMED_PLAYER = 'O jogador';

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
  return owner?.label ?? UNNAMED_PLAYER;
}

/** The name of the table creature that made the hit, or `''` for a character's or an NPC's own feature (#874). */
export function creatureName(attacker: Combatant | undefined): string {
  return attacker?.kind === CombatantKind.CREATURE ? attacker.label : '';
}

/** What the card calls the offer: "Explosão Repulsiva", or "Canhão: empurrão" for a creature's hit. */
export function riderTitle(o: HitRiderOffer, creature: string): string {
  return creature ? `${creature}: ${o.actionNamePt.toLowerCase()}` : o.actionNamePt;
}

/** The title of an offer's card, and its name in the question that ends the turn. */
export function riderName(o: HitRiderOffer, combatants: readonly Combatant[]): string {
  switch (o.kind) {
    case HitRiderKind.OPEN_HAND:
      return 'Técnica da Mão Aberta';
    case HitRiderKind.STUNNING_STRIKE:
      return 'Golpe Atordoante';
    default:
      return riderTitle(o, creatureName(combatants.find((c) => c.id === o.attackerId)));
  }
}

/** The offers of `ids` still to decide, named with their targets: "A em Goblin 1 e em Goblin 2 e B em Goblin 3", or `''`. */
export function undecidedNames(
  e: Encounter,
  ids: ReadonlySet<string>,
  over: ReadonlySet<string>,
): string {
  const targets = new Map<string, Set<string>>();
  for (const o of e.hitRiders ?? []) {
    if (o.kind !== HitRiderKind.REMINDER && ids.has(o.attackerId) && !over.has(o.id)) {
      const name = riderName(o, e.combatants);
      const label = e.combatants.find((c) => c.id === o.targetId)?.label ?? '';
      targets.set(name, (targets.get(name) ?? new Set()).add(`em ${label}`));
    }
  }
  return listWithE([...targets].map(([name, at]) => `${name} ${listWithE([...at])}`));
}

/** The riders an attacker still has to decide on, each name once: "Explosão Repulsiva e Puxão Sombrio", or `''`. */
export function leftToDecide(e: Encounter | null | undefined, attackerId: string): string {
  const creature = creatureName(e?.combatants.find((c) => c.id === attackerId));
  const names = (e?.hitRiders ?? [])
    .filter((o) => o.kind === HitRiderKind.FEATURE && o.attackerId === attackerId)
    .map((o) => (creature ? o.actionNamePt.toLowerCase() : o.actionNamePt));
  return listWithE([...new Set(names)]);
}

/** A creature's hit moves away from the creature, never from whoever reads it; the one distance there is goes in the sentence. */
function creatureMove(o: HitRiderOffer, creature: string): string {
  const only = o.maxFt > SQUARE_FT ? '' : ` ${metersText(o.maxFt)}`;
  return isPull(o)
    ? `Puxa${only} em linha reta, na direção ${ofThe([creature])}.`
    : `Empurra${only} em linha reta, para longe ${ofThe([creature])}.`;
}

/** What the card says it does. With no map the master places the creature; with a save, the DC is said only when sent. */
export function riderSentence(o: HitRiderOffer, noMap: boolean, from = '', creature = ''): string {
  const save = o.saveAbility
    ? `Teste de ${abilityName(o.saveAbility, '')}${o.saveDc > 0 ? ` ${dcLabel(o.saveDc)}` : ''}. `
    : '';
  if (isEffect(o)) {
    // The server's sentence, as it is; a map changes nothing of it.
    return save ? `${save}Se falhar: ${o.effectTextPt}` : o.effectTextPt;
  }
  if (noMap) {
    return 'O combate não tem mapa: o mestre posiciona a criatura.';
  }
  if (save) {
    const moved = isPull(o) ? 'puxado' : 'empurrado';
    return `${save}Se falhar, é ${moved} até ${metersText(o.maxFt)}.`;
  }
  if (creature) {
    return creatureMove(o, creature);
  }
  return isPull(o)
    ? `Puxa em linha reta, na ${from ? `direção de ${from}` : 'sua direção'}.`
    : `Empurra em linha reta, para longe de ${from || 'você'}.`;
}

/** "Empurrar 3 m", "Tentar puxar 1,5 m", or the verb alone with no map; "Aplicar" or "Tentar aplicar" for an effect. */
export function riderButton(o: HitRiderOffer, feet: number, noMap: boolean): string {
  if (isEffect(o)) {
    return o.saveAbility ? 'Tentar aplicar' : 'Aplicar';
  }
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
  const feature = r.sourceNamePt || name;
  // Never says why a target got nothing: the reason is the master's alone, on the log.
  if (r.choice === HitRiderChoice.APPLY) {
    if (r.noEffect) {
      return `${feature}: não teve efeito em ${target}.`;
    }
    if (r.result === HitRiderLogResult.SAVED) {
      return `${feature}: ${target} passou no teste.`;
    }
    return r.result === HitRiderLogResult.FAILED
      ? `${feature}: ${target} falhou no teste; aplicado.`
      : `${feature} em ${target}: aplicado.`;
  }
  const moved = pushText(r) || 'não saiu do lugar';
  if (r.result === HitRiderLogResult.SAVED) {
    return `${feature}: ${target} passou no teste e não saiu do lugar.`;
  }
  return r.result === HitRiderLogResult.FAILED
    ? `${feature}: ${target} falhou no teste; ${moved}.`
    : `${target}: ${moved}.`;
}
