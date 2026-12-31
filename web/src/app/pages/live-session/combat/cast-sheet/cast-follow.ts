import { type Signal, effect, signal, untracked } from '@angular/core';

import { CombatLogKind } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { openPendingDamages } from '../../../../core/combat/attack-flow';
import type { CombatClient } from '../../../../core/combat/combat-client';
import { watchUndoneRoll } from '../../../../core/combat/undone-watch';
import { type SheetNotice, readersTurn, sheetNotice } from '../sheet-undone';
import type { CastDamage } from './cast-damage';
import type { CastState } from './cast-state';

/**
 * What the player's cast sheet says when the master undoes: the whole cast (the notice), or its damage alone (the sheet
 * asks for the roll again). Call it in the sheet's injection context; a sheet given no `undo` follows nothing.
 */
export function followCast(
  s: CastState,
  damage: CastDamage,
  api: Pick<CombatClient, 'moves'>,
): Signal<SheetNotice | null> {
  const { data } = s;
  if (!data.undo) {
    return signal(null);
  }
  const undone = watchUndoneRoll(data.undo.log, () => data.state.encounter(), {
    encounterId: data.encounterId,
    actorId: data.casterId,
    kind: CombatLogKind.SPELL_CAST,
    key: data.spellKey,
    sent: () => s.sent() || s.done(),
    resumed: !!data.resume,
    slotPaidBefore: !!data.release,
  });
  effect(() => {
    const u = undone();
    if (u?.kind === 'damage') {
      untracked(() => void rollAgain(s, damage, api, u.n));
    }
  });
  return sheetNotice({
    lead: 'O mestre desfez esta magia.',
    undone,
    turnLeft: data.undo.turnLeft,
    mine: () => readersTurn(data.state.encounter()),
    rolled: () => !!data.release || s.sent() || s.done(),
  });
}

/** Only the damage was undone: the damages of the cast are read again as they are now. */
async function rollAgain(
  s: CastState,
  damage: CastDamage,
  api: Pick<CombatClient, 'moves'>,
  n: number,
): Promise<void> {
  const { campaignId, encounterId, casterId } = s.data;
  try {
    const res = await api.moves.turnOptions(campaignId, encounterId, casterId);
    const now = openPendingDamages(res.pendingDamages).filter((p) => damage.pendings().has(p.id));
    if (now.length > 0) {
      s.typing.set(false);
      damage.redo(now, n);
    }
  } catch {
    // The sheet keeps what it shows.
  }
}
