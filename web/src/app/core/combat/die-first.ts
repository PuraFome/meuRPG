// A held roll of the player's character goes first. The server keeps one open die question for each roller and refuses
// that roller's other rolls until it is answered, so a question that needs a d20 of the character waits for the die.

import {
  type Combatant,
  type Encounter,
  HeldRollKind,
  type HeldRollOffer,
  type OpportunityOffer,
  ReactionKind,
  type ReactionWindow,
  ReadiedKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { heldOfferOf, weaponHold } from '../held-rolls/held-roll-offer';
import { isCreature } from './creature-names';
import { offersToAnswer } from './opportunity';
import { openWindows } from './reactions';
import { readiedOfWindow } from './reaction-readied';
import { ReleaseAsking } from './release-question';

/** Whether a question of this kind asks a d20 of its reactor; `readied` is the kind of the readied action of a window. */
export function needsOwnD20(kind: ReactionKind, readied?: ReadiedKind): boolean {
  switch (kind) {
    case ReactionKind.OPPORTUNITY:
    case ReactionKind.CONCENTRATION_SAVE:
    case ReactionKind.EFFECT_SAVE:
      return true;
    case ReactionKind.READIED:
      return readied !== ReadiedKind.MOVE && readied !== ReadiedKind.OTHER;
    default:
      return false;
  }
}

/** The die held for the player's own character, when `reactorId` is that character; a creature's is another roller. */
export function ownDie(e: Encounter, reactorId: string): HeldRollOffer | null {
  const reactor: Combatant | undefined = e.combatants.find((c) => c.id === reactorId);
  return reactor?.mine && !isCreature(reactor) ? (heldOfferOf(reactor) ?? null) : null;
}

/** Whether the die is the one the window's own sheet asks: of its save, or of its readied release. */
function windowAsks(e: Encounter, w: ReactionWindow, die: HeldRollOffer): boolean {
  switch (w.kind) {
    case ReactionKind.CONCENTRATION_SAVE:
      return die.kind === HeldRollKind.CONCENTRATION_SAVE;
    case ReactionKind.EFFECT_SAVE:
      return die.kind === HeldRollKind.EFFECT_SAVE;
    case ReactionKind.READIED:
      return new ReleaseAsking(readiedOfWindow(e, w), w).owns(die, e);
    default:
      return false;
  }
}

/** The die that comes before this window, or `null` when the window opens as any other. */
export function dieBeforeWindow(e: Encounter, w: ReactionWindow): HeldRollOffer | null {
  const die = ownDie(e, w.reactorId);
  if (!die || !needsOwnD20(w.kind, readiedOfWindow(e, w)?.kind)) {
    return null;
  }
  return windowAsks(e, w, die) ? null : die;
}

/** Whether the die is the one of the attack that answers this offer. */
export function answersOffer(die: HeldRollOffer, offer: OpportunityOffer): boolean {
  const hold = weaponHold(die);
  return (
    !!hold && hold.targetId === offer.moverId && offer.attacks.some((a) => a.key === hold.attackKey)
  );
}

/** The player's windows and offers that wait for a die of another question, by id. */
export function questionsWaitingForDie(e: Encounter): string[] {
  const windows = openWindows(e).filter((w) => w.forYou && !!dieBeforeWindow(e, w));
  const offers = offersToAnswer(e).filter((o) => {
    const die = ownDie(e, o.reactorId);
    return !!die && !answersOffer(die, o);
  });
  return [...windows, ...offers].map((q) => q.id);
}
