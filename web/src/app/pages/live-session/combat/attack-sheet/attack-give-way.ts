import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { awaitsReaction } from '../../../../core/combat/attack-flow';
import { ownDie } from '../../../../core/combat/die-first';
import type { HeldRollController } from '../../../../core/held-rolls/held-roll-controller';
import type { HeldVanishWatch } from '../../../../core/held-rolls/held-vanish';
import { damageLeft } from '../damage-left';
import { givesWayToDie, givesWayWhenSettled, holdsQuestionWhile } from '../settled-sheet';
import type { Standing } from '../../../../shared/sheet/fight-sheets';
import { sheetStands } from '../../../../shared/sheet/turn-standing';
import type { AttackSheetData } from './attack-sheet-types';
import type { AttackState } from './attack-state';

/** What the attack sheet knows of itself to tell whether it still has something to ask. */
export interface AttackAsking {
  close(): void;
  readonly data: AttackSheetData;
  readonly s: AttackState;
  readonly question: HeldRollController;
  readonly vanish: HeldVanishWatch;
}

/** An attack that answers a question (an opportunity offer, the monk's throw back, a held roll) gives way once it is over.
 * Call it in the sheet's injection context. */
export function attackGivesWay(sheet: AttackAsking): void {
  const { opportunity, catchWindowId, held, state } = sheet.data;
  const { s, data } = sheet;
  // A held roll asked here is on screen, so no pill says that it waits.
  holdsQuestionWhile(state, () => !!sheet.question.offer());
  const left = damageLeft({
    ...data,
    actorId: data.attackerId,
    ids: () => (s.stage() === 'damage' ? [s.pending()?.id ?? ''] : []),
  });
  sheetStands(
    () => standing(sheet, left),
    () => sheet.close(),
  );
  if (opportunity ? !opportunity.byMaster : !!catchWindowId || !!held) {
    givesWayWhenSettled(sheet, state, () => settled(sheet));
  }
  if (opportunity && !opportunity.byMaster) {
    givesWayToDie(sheet, state, (e) => behindDie(sheet, e));
  }
}

/** Where the attack stands when the turn passes (`Standing`). An offer and a caught missile are not of a turn. */
function standing({ data, s, question, vanish }: AttackAsking, left: () => boolean): Standing {
  // What the master undid, or a turn that went back, stays until the person closes it.
  if (s.notice()) {
    return 'apart';
  }
  if (s.asking()) {
    return question.offer() || !vanish.notice() ? 'waits' : 'settled';
  }
  if (s.busy()) {
    return 'waits';
  }
  if (s.stage() === 'damage') {
    return left() ? 'settled' : 'waits';
  }
  if (s.stage() === 'done') {
    return awaitsReaction(s.pending()) || s.roll()?.heldForReaction ? 'waits' : 'result';
  }
  const offered = (!!data.opportunity && !data.opportunity.byMaster) || !!data.catchWindowId;
  return offered ? 'apart' : 'unsent';
}

/** The roll is still to make and a die of the character, which this sheet does not ask, comes before it. */
function behindDie({ data, s, question }: AttackAsking, e: Encounter): boolean {
  const beforeRoll = s.stage() === 'target' || s.stage() === 'roll';
  return beforeRoll && !s.busy() && !question.offer() && !!ownDie(e, data.attackerId);
}

/** Nothing left to ask: the attack is over, its die's question is gone (the master answered it, or the roll was taken
 * back), or its offer was answered elsewhere before the roll. */
function settled({ data, s, question, vanish }: AttackAsking): boolean {
  if (s.busy()) {
    return false;
  }
  if (s.stage() === 'done') {
    return !awaitsReaction(s.pending()) && !s.roll()?.heldForReaction;
  }
  if (s.asking() && !question.offer() && !!vanish.notice()) {
    return true;
  }
  const offerId = data.opportunity?.offerId;
  const offers = data.state.encounter()?.opportunityOffers ?? [];
  const beforeRoll = s.stage() === 'target' || s.stage() === 'roll';
  return beforeRoll && !!offerId && !offers.some((o) => o.id === offerId);
}
