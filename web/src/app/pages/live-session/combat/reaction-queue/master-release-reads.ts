import {
  type Encounter,
  type PendingDamage,
  PendingDamageStatus,
  ReadiedKind,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { openPendingDamages } from '../../../../core/combat/attack-flow';
import type { CombatClient } from '../../../../core/combat/combat-client';
import { readiedAim } from '../../../../core/combat/readied-aim';
import { releaseStart } from '../../../../core/combat/readied-release';
import type { GoneView } from '../../../../core/combat/release-text';
import type { MasterReleasePicked } from './master-release-picked';

// What a step of the master reads from the server for itself (#938).

/** Which release the reads are of. */
export interface ReleaseOf {
  readonly api: Pick<CombatClient, 'moves'>;
  readonly campaignId: string;
  readonly encounterId: string;
  readonly reactorId: string;
}

/** The damages the release left to roll: the readier's, of the held action, not the ones owed before the use was sent. */
export async function damagesLeft(
  of: ReleaseOf,
  actionKey: string,
  owedBefore: readonly string[],
): Promise<readonly PendingDamage[]> {
  const res = await of.api.moves.turnOptions(of.campaignId, of.encounterId, of.reactorId);
  return openPendingDamages(res.pendingDamages).filter(
    (p) =>
      p.status !== PendingDamageStatus.ROLLED &&
      p.attackerId === of.reactorId &&
      p.attackKey === actionKey &&
      !owedBefore.includes(p.id),
  );
}

/** The readier's turn options read again, with what they say of the held action. */
export async function pickedWithOptions(
  of: ReleaseOf,
  picked: MasterReleasePicked,
  encounter: Encounter,
): Promise<MasterReleasePicked> {
  const options = await of.api.moves.turnOptions(of.campaignId, of.encounterId, of.reactorId);
  const aim = readiedAim(options, picked.readied, encounter, of.reactorId, true);
  return {
    ...picked,
    options,
    plan: aim.plan,
    pick: aim.plan ? releaseStart(aim.plan, picked.readied.targetCombatantId) : picked.pick,
    target: picked.target ?? aim.chosen,
  };
}

/** Whether the held spell's details say what it rolls: a move, a spell on the map and the darts need none. */
export function needsDetails({ readied, plan }: MasterReleasePicked): boolean {
  return readied.kind === ReadiedKind.SPELL && !!plan && !plan.onMap && plan.rule.kind !== 'darts';
}

/** A window that went away, in one sentence. */
export function goneSentence(view: GoneView | null, spell: boolean): string {
  if (!view) {
    return '';
  }
  // The words of a spell or a move that did not happen do not fit a weapon: the sentence stops at "A janela fechou.".
  const rest = !spell && view.lead === 'A janela fechou.' ? '' : view.rest;
  return rest ? `${view.lead} ${rest}` : view.lead;
}
