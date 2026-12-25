// A held weapon attack roll of the player's character goes before the questions that need its d20. The server keeps one
// open die question for each roller and refuses that roller's other rolls until it is answered; the page's button reaches
// this one, so those questions wait for it. No other held die makes a question wait.

import {
  type Combatant,
  type Encounter,
  type HeldRollOffer,
  type OpportunityOffer,
  ReactionKind,
  type ReactionWindow,
  ReadiedKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { heldOfferOf, weaponHold } from '../held-rolls/held-roll-offer';
import { isCreature } from './creature-names';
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

/** The held weapon attack roll of the player's own character, when `reactorId` is that character; a creature's is another
 * roller. */
export function ownDie(e: Encounter, reactorId: string): HeldRollOffer | null {
  const reactor: Combatant | undefined = e.combatants.find((c) => c.id === reactorId);
  return reactor?.mine && !isCreature(reactor) ? weaponHold(heldOfferOf(reactor)) : null;
}

/** The die that comes before this window, or `null` when the window opens as any other. A readied window whose own sheet
 * asks the die, as its release's, opens. */
export function dieBeforeWindow(e: Encounter, w: ReactionWindow): HeldRollOffer | null {
  const die = ownDie(e, w.reactorId);
  const readied = readiedOfWindow(e, w);
  if (!die || !needsOwnD20(w.kind, readied?.kind)) {
    return null;
  }
  const releases = w.kind === ReactionKind.READIED && new ReleaseAsking(readied, w).owns(die, e);
  return releases ? null : die;
}

/** The saving throw of an effect that waits for this player and that no die of theirs comes before. */
export function ownEffectSaveWindow(e: Encounter): ReactionWindow | null {
  return (
    openWindows(e).find(
      (w) => w.forYou && w.prompt.case === 'effectSave' && !dieBeforeWindow(e, w),
    ) ?? null
  );
}

/** Whether the die is the one of the attack that answers this offer. */
export function answersOffer(die: HeldRollOffer, offer: OpportunityOffer): boolean {
  const hold = weaponHold(die);
  return (
    !!hold && hold.targetId === offer.moverId && offer.attacks.some((a) => a.key === hold.attackKey)
  );
}
