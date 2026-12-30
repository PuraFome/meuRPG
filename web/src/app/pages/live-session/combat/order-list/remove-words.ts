// What "Remover do combate" asks of a player's character in a running fight (#1662): who leaves, what goes with them,
// who has the turn then and how to come back; or the damage that still names one of them, which holds the answer.
import {
  type Combatant,
  type Encounter,
  EncounterStatus,
  type PendingDamage,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { openPendingDamages } from '../../../../core/combat/attack-flow';
import { isPlayer } from '../../../../core/combat/combat-view';
import { isCreature } from '../../../../core/combat/creature-names';
import { ofCombatant } from '../../../../core/combat/initiative-fix';
import { afterTurn, listNames, turnMembers } from '../../../../core/combat/joint-turn';
import { creatureParts } from '../../../../core/combat/left-words';
import { article } from '../../../../core/format/article';

/** The question as `LoseQuestion` draws it: `lead` is in bold before the first line, `off` turns "Remover" off. */
export interface LeaveQuestion {
  readonly question: string;
  readonly lead: string;
  readonly text: string;
  readonly lines: readonly string[];
  readonly off: boolean;
}

/** An NPC any time; a player's character only out of a running fight. */
export function canRemove(e: Encounter, c: Combatant): boolean {
  return isPlayer(c) ? e.status === EncounterStatus.ACTIVE : !isCreature(c);
}

/** `null` for anyone but a player's character: an NPC keeps its bare question. */
export function leaveQuestion(
  e: Encounter,
  id: string | null,
  pending: readonly PendingDamage[],
): LeaveQuestion | null {
  const c = e.combatants.find((x) => x.id === id);
  if (!c || !isPlayer(c)) {
    return null;
  }
  const creatures = e.combatants.filter(
    (x) => isCreature(x) && x.ownerCharacterId === c.characterId,
  );
  const who = listNames([c.label, ...creatureParts(creatures.map((x) => x.label))]);
  const question = `Remover ${who} do combate?`;
  const leaving = new Set([c, ...creatures].map((x) => x.id));
  const waits = waiting(e, leaving, pending);
  if (waits) {
    return { question, ...waits, lines: [], off: true };
  }
  const what = c.concentrationSpell ? 'os PV, os efeitos e a concentração' : 'os PV e os efeitos';
  const turn = turnLine(e, leaving);
  return {
    question,
    lead: '',
    text: `${c.label} leva ${what}.`,
    lines: [...(turn ? [turn] : []), 'Para voltar: “Adicionar combatentes”, com nova iniciativa.'],
    off: false,
  };
}

/** The first open damage that names one who would leave, as attacker or as target, or `null`. */
function waiting(e: Encounter, leaving: ReadonlySet<string>, pending: readonly PendingDamage[]) {
  const find = (id: string) => e.combatants.find((x) => x.id === id);
  const p = openPendingDamages(pending).find(
    (d) => find(d.targetId) && (leaving.has(d.targetId) || leaving.has(d.attackerId)),
  );
  if (!p) {
    return null;
  }
  const target = find(p.targetId)!;
  const at = isPlayer(target) ? 'em' : article(target.label) === 'a' ? 'na' : 'no';
  const on = `${at} ${target.label}`;
  if (p.status === PendingDamageStatus.ROLLED) {
    const kind = p.healing ? 'de cura' : 'de dano';
    return {
      lead: `Falta aplicar ${p.amountAfterSteps ?? p.amount} ${kind} ${on}.`,
      text: 'Aplique ou descarte em “Turno” primeiro.',
    };
  }
  const attacker = find(p.attackerId);
  const by = attacker ? ` ${ofCombatant(attacker.label, isPlayer(attacker))}` : '';
  return {
    lead: '',
    text: `Falta rolar ${p.healing ? 'a cura' : 'o dano'}${by} ${on}. Role e aplique em “Turno” primeiro.`,
  };
}

/** Only when one who leaves is on turn: who of a joint turn stays in it, else who is next once all of them are gone. */
function turnLine(e: Encounter, leaving: ReadonlySet<string>): string {
  const group = turnMembers(e);
  if (!group.some((m) => leaving.has(m.id))) {
    return '';
  }
  const stay = group.filter((m) => !leaving.has(m.id) && !m.turnPartEnded).map((m) => m.label);
  if (stay.length > 0) {
    return `${listNames(stay)} ${stay.length > 1 ? 'continuam' : 'continua'} na vez.`;
  }
  const inGroup = new Set(group.map((m) => m.id));
  const rest = e.combatants.filter((x) => !leaving.has(x.id) || inGroup.has(x.id));
  const next = afterTurn({ ...e, combatants: rest });
  if (!next) {
    return '';
  }
  // A player takes no article; "os Goblins" brings its own.
  const bare =
    /^(os|as) /.test(next.name) || rest.some((x) => isPlayer(x) && x.label === next.name);
  const one = next.name.split(' ')[0];
  const gender = next.plural ? `${article(one.replace(/s$/, ''))}s` : article(next.name);
  return `O turno passa para ${bare ? '' : `${gender} `}${next.name}.`;
}
