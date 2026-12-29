import {
  type Encounter,
  type PendingDamage,
  ReactionKind,
  type ReactionWindow,
  CombatantKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { EffectPhase } from '../../../gen/meurpg/play/v1/lasting_effects_pb';
import { ofThe } from './move-plan';
import { listNames, turnMembers } from './joint-turn';
import { cameToMaster, contestWindows, holdingWindows } from './reactions';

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
 * `tookCast` says the creature's own damage is of this cast: a window says the dealer and the attack, not the cast. */
export function applyHeldReason(
  e: Encounter,
  p: PendingDamage,
  tookCast: (combatantId: string) => boolean,
): string {
  const beside = (w: ReactionWindow): boolean => {
    if (!p.castId || w.reactorId === p.targetId || !tookCast(w.reactorId)) {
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

/** The master's bar while a window is open: "Esperando a sua reação: Mago 1" or who the master waits on. */
export function windowsBarText(e: Encounter): string {
  const open = holdingWindows(e);
  if (open.length === 0) {
    return '';
  }
  // A player's reaction that came to the master after 10 s without an answer (C8-04).
  const late = open.filter(cameToMaster);
  if (late.length > 0) {
    // Repreensão Infernal's second step is the master's roll of the aggressor's save: the player has answered already.
    const rolls = late.filter((w) => w.secondStep && w.prompt.case === 'hellishRebukeSave');
    const due = late.filter((w) => !rolls.includes(w));
    const aggressors = rolls.flatMap((w) =>
      w.prompt.case === 'hellishRebukeSave' ? [w.prompt.value.aggressorLabel] : [],
    );
    const parts = [
      due.length > 0
        ? `responder por ${listNames([...new Set(due.map((w) => w.reactorLabel))])}`
        : '',
      rolls.length > 0 ? `o teste ${ofThe([...new Set(aggressors)])}` : '',
    ];
    return `Falta ${parts.filter(Boolean).join(' e ')}`;
  }
  const mine = open.filter(
    (w) => !w.reactorIsPlayer && !combatantIsPlayer(e, w.reactorId) && w.reactorLabel,
  );
  // The Legendary Resistance window has no reactor: it is the master's alone to answer.
  const asked = open.some(
    (w) => w.kind === ReactionKind.MASTER_CHECK || w.kind === ReactionKind.LEGENDARY_RESISTANCE,
  );
  if (mine.length > 0 || asked) {
    return mine.length > 0
      ? `Esperando a sua reação: ${listNames([...new Set(mine.map((w) => w.reactorLabel))])}`
      : 'Esperando a sua resposta';
  }
  return `Esperando a reação de ${listNames([...new Set(open.map((w) => w.reactorLabel))])}`;
}
