import { Code, ConnectError } from '@connectrpc/connect';

import { EncounterBlockedReason } from '../../../gen/meurpg/play/v1/combat_pb';
import { combatErrorMessage, encounterBlocked } from './combat-errors';
import { listNames } from './conditions';
import { zoneOutOfReach } from './zone-move';

const ZONE_GONE = 'Essa zona não existe mais, ou você não a vê. A tela foi atualizada.';

function code(err: unknown): Code {
  return ConnectError.from(err, Code.Unavailable).code;
}

/** The words of a refused `MoveSpellZone`: the range in meters and how far past it, else the other combat refusals. */
export function zoneMoveError(err: unknown, rangeFt: number, subject?: string): string {
  const blocked = encounterBlocked(err);
  if (blocked?.reason === EncounterBlockedReason.TARGET_OUT_OF_REACH) {
    return zoneOutOfReach(blocked.missingFt, rangeFt, subject);
  }
  if (!blocked && code(err) === Code.NotFound) {
    return ZONE_GONE;
  }
  if (!blocked && code(err) === Code.PermissionDenied) {
    return 'Só quem lançou a magia, na vez dela, pode mover a zona.';
  }
  return combatErrorMessage(err, 'mover a zona');
}

/** The words of a refused `MoveSpellZone` that sent a list: what is gone may be the zone or somebody in the list. */
export function zoneMoveListError(err: unknown, rangeFt: number, subject?: string): string {
  return !encounterBlocked(err) && code(err) === Code.NotFound
    ? 'A zona ou alguém da lista não está mais no combate, ou você não vê mais. Confira a lista.'
    : zoneMoveError(err, rangeFt, subject);
}

/** The words of a refused `EndSpellZone`. */
export function zoneEndError(err: unknown): string {
  if (code(err) === Code.NotFound) {
    return ZONE_GONE;
  }
  if (code(err) === Code.PermissionDenied) {
    return 'Só o mestre encerra uma zona.';
  }
  return combatErrorMessage(err, 'encerrar a zona');
}

/** The words of a refused `SetSpellZoneMembers`. `names` reads the labels of the combatants the server says left. */
export function zoneMembersError(
  err: unknown,
  names: (ids: readonly string[]) => string[],
): string {
  const blocked = encounterBlocked(err);
  if (blocked?.reason === EncounterBlockedReason.ZONE_MEMBERS_CHANGED) {
    const left = names(blocked.combatantIds);
    const what =
      left.length === 0
        ? 'Quem está na área mudou.'
        : `${listNames(left)} ${left.length === 1 ? 'saiu' : 'saíram'} do combate.`;
    return `${what} A lista foi atualizada: confira e salve de novo.`;
  }
  if (code(err) === Code.PermissionDenied) {
    return 'Só o mestre diz quem está na área.';
  }
  return combatErrorMessage(err, 'salvar quem está na área');
}

/** The zone ended while its edit was open. */
export const ZONE_ENDED_UNDER_EDIT = 'Essa zona não existe mais. A tela foi atualizada.';

/** True for the answer to an edit of a zone that is gone. */
export function zoneIsGone(err: unknown): boolean {
  return !encounterBlocked(err) && code(err) === Code.NotFound;
}
