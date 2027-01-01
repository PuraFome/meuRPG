import {
  type Encounter,
  type OpportunityOffer,
  type PendingDamage,
  ReactionKind,
  type ReactionWindow,
  CombatantKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { EffectPhase } from '../../../gen/meurpg/play/v1/lasting_effects_pb';
import { ofThe } from './move-plan';
import { listNames, turnMembers } from './joint-turn';
import { offersToAnswer, reactorIsMasters } from './opportunity';
import {
  MASTER_WAIT_TITLE,
  cameToMaster,
  contestWindows,
  holdingWindows,
  reactionWait,
} from './reactions';

/** "do Mago 1" for an NPC, "de Pensantus" for a player's character: a player's name takes no article. */
export function ofReactor(w: ReactionWindow, player: boolean): string {
  return player ? `de ${w.reactorLabel}` : ofThe([w.reactorLabel]);
}

export function combatantIsPlayer(e: Encounter, id: string): boolean {
  return e.combatants.some((c) => c.id === id && c.kind === CombatantKind.PLAYER);
}

/** Why a held action of the master is off while a window is open: "Espere a reação do Mago 1." or "Responda ao pedido acima.". */
export function heldReason(e: Encounter, open = holdingWindows(e)): string {
  const of = (w: ReactionWindow): string =>
    ofReactor(w, w.reactorIsPlayer || combatantIsPlayer(e, w.reactorId));
  if (open.length === 0) {
    return '';
  }
  const first = open.find((w) => w.answerNow) ?? open[0];
  if (
    first.kind === ReactionKind.MASTER_CHECK ||
    first.kind === ReactionKind.LEGENDARY_RESISTANCE
  ) {
    return 'Responda ao pedido acima.';
  }
  if (new Set(open.map((w) => w.reactorId)).size > 1) {
    const offers = offersToAnswer(e).filter((o) => open.some((w) => w.id === o.id));
    return `${tableWaits(e, open, offers).text}.`;
  }
  if (first.kind === ReactionKind.CONCENTRATION_SAVE) {
    return `Espere o teste de concentração ${of(first)}.`;
  }
  return first.reactorLabel ? `Espere a reação ${of(first)}.` : 'Responda ao pedido acima.';
}

/** A save an effect asked on damage: not one of a zone, of a turn's start, or of the end of the turn of who saves. */
function savesOnDamage(e: Encounter, w: ReactionWindow): boolean {
  return (
    w.prompt.case === 'effectSave' &&
    w.prompt.value.phase === EffectPhase.END &&
    !w.prompt.value.zoneId &&
    !turnMembers(e).some((c) => c.id === w.reactorId)
  );
}

/** Why "Aplicar" of this damage is off, or ''. A save that another creature owes for the same cast does not hold it.
 * A window says no cast: only the server tells an earlier cast's damage from this one's (RN-31). */
export function applyHeldReason(e: Encounter, p: PendingDamage): string {
  const beside = (w: ReactionWindow): boolean => {
    if (!p.castId || w.reactorId === p.targetId) {
      return false;
    }
    if (w.kind === ReactionKind.EFFECT_SAVE) {
      return savesOnDamage(e, w);
    }
    return (
      w.kind === ReactionKind.CONCENTRATION_SAVE &&
      w.trigger?.actorId === p.attackerId &&
      w.trigger?.actionKey === p.attackKey
    );
  };
  // A contest's window holds the damage too; the question about hidden creatures does not.
  const open = [...holdingWindows(e), ...contestWindows(e).filter((w) => !w.holdsNothing)];
  return heldReason(
    e,
    open.filter((w) => !beside(w)),
  );
}

/** One who is awaited: a creature of the master's, or a player's (`late`: the answer came to the master). */
interface Awaited {
  readonly id: string;
  readonly label: string;
  readonly masters: boolean;
  readonly late: boolean;
}

/** How long the players' joined names may be before the rest is a count: the band is one line on a phone. */
const NAMES_FIT = 30;

/** How many of these names fit, always at least one. */
function fitting(names: readonly string[]): number {
  let n = 1;
  while (n < names.length && listNames(names.slice(0, n + 1)).length <= NAMES_FIT) {
    n++;
  }
  return Math.min(n, names.length);
}

/** Everybody awaited by these windows and offers, each once, in initiative order. An offer's own window says only that
 * it is late. */
function awaitedOf(
  e: Encounter,
  windows: readonly ReactionWindow[],
  offers: readonly OpportunityOffer[],
): Awaited[] {
  const all = [
    ...windows
      .filter((w) => w.kind !== ReactionKind.OPPORTUNITY && w.reactorLabel)
      .map((w) => ({
        id: w.reactorId,
        label: w.reactorLabel,
        masters: !w.reactorIsPlayer && !combatantIsPlayer(e, w.reactorId),
        late: cameToMaster(w),
      })),
    ...offers.map((o) => ({
      id: o.reactorId,
      label: o.reactorLabel,
      masters: reactorIsMasters(e, o),
      late: e.reactionWindows.some((w) => w.id === o.id && cameToMaster(w)),
    })),
  ];
  const once = new Map<string, Awaited>();
  for (const a of all) {
    once.set(a.id, { ...a, late: a.late || !!once.get(a.id)?.late });
  }
  const at = (a: Awaited): number => e.combatants.findIndex((c) => c.id === a.id);
  return [...once.values()].sort((a, b) => at(a) - at(b));
}

/** A piece of the sentence: as it reads by itself, and inside "Falta …, … e …". */
interface Part {
  readonly alone: string;
  readonly joined: string;
}

/** The players' pieces: the late ones the master may answer for, and the others; who comes first opens. */
function playerParts(players: readonly Awaited[]): Part[] {
  const named = players.slice(0, fitting(players.map((p) => p.label)));
  const more = players.length - named.length;
  const groups = [...new Set(named.map((p) => p.late))];
  return groups.map((late, i) => {
    const names = named.filter((p) => p.late === late).map((p) => p.label);
    const said =
      more > 0 && i === groups.length - 1 ? `${names.join(', ')} e mais ${more}` : listNames(names);
    const joined = late ? `responder por ${said}` : `a reação de ${said}`;
    return { alone: late ? `Falta ${joined}` : `Esperando ${joined}`, joined };
  });
}

/**
 * Who the table waits for, as the master reads it: the band, the sheets that wait and the card of a cast that waits.
 * The master's own roll first (Repreensão Infernal's aggressor's save, late or not), then his creatures or the
 * question for him, then the players, over the windows that hold and the opportunity offers. `roll`: that roll is
 * missing, and it has no clock.
 */
export function tableWaits(
  e: Encounter,
  windows: readonly ReactionWindow[] = holdingWindows(e),
  offers: readonly OpportunityOffer[] = offersToAnswer(e),
): { readonly text: string; readonly roll: boolean } {
  const rolls = windows.filter((w) => w.secondStep && w.prompt.case === 'hellishRebukeSave');
  const aggressors = rolls.flatMap((w) =>
    w.prompt.case === 'hellishRebukeSave' ? [w.prompt.value.aggressorLabel] : [],
  );
  const awaited = awaitedOf(
    e,
    windows.filter((w) => !rolls.includes(w)),
    offers,
  );
  const parts: Part[] = [];
  if (rolls.length > 0) {
    const roll = `o teste ${ofThe([...new Set(aggressors)])}`;
    parts.push({ alone: `Falta ${roll}`, joined: roll });
  }
  const mine = listNames(awaited.filter((a) => a.masters).map((a) => a.label));
  // The Legendary Resistance window has no reactor: it is the master's alone to answer.
  const asked = windows.some(
    (w) => w.kind === ReactionKind.MASTER_CHECK || w.kind === ReactionKind.LEGENDARY_RESISTANCE,
  );
  if (mine) {
    parts.push({ alone: `Esperando a sua reação: ${mine}`, joined: `a sua reação (${mine})` });
  } else if (asked) {
    parts.push({ alone: 'Esperando a sua resposta', joined: 'a sua resposta' });
  }
  parts.push(...playerParts(awaited.filter((a) => !a.masters)));
  const text =
    parts.length > 1 ? `Falta ${listNames(parts.map((p) => p.joined))}` : (parts[0]?.alone ?? '');
  return { text, roll: rolls.length > 0 };
}

/** The line of a sheet whose hit or cast waits: the master reads who is awaited, a player what the server wrote for them. */
export function awaitedLine(e: Encounter | null, master: boolean): string {
  if (master) {
    return `${(e && tableWaits(e).text) || 'Falta a reação do alvo'}.`;
  }
  return `${(e && reactionWait(e)?.title) || MASTER_WAIT_TITLE}.`;
}
