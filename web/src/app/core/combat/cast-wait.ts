import { computed, signal } from '@angular/core';

import {
  type Combatant,
  type Encounter,
  EncounterStatus,
  type HeldRollOffer,
  type ReactionWindow,
  ReadiedKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { heldOfferOf } from '../held-rolls/held-roll-offer';
import { isReadiedWindow, readiedOfWindow } from './reaction-readied';
import { SPELL_REACTIONS_TITLE } from './reaction-groups';
import { reactionCards } from './reaction-master';
import { MASTER_WAIT_TITLE, reactionWait } from './reactions';

/**
 * A cast that waits for somebody's answer (RN-31): `CastSpell` answers with the combat and no cast, nothing is spent, and the
 * sheet keeps what was chosen until a newer combat says the wait is over. A player reads the same words whatever holds the
 * cast: never who may answer, nor that it is a reaction (RN-10).
 */

/** What the client throws for a cast that waits: not an error, but the call has no cast to give. */
export class CastHeld extends Error {
  constructor(readonly encounter: Encounter) {
    super('The cast waits for an answer');
    this.name = 'CastHeld';
  }
}

/** The cast that waits: the combat the server answered it with, who casts, and whether it releases a readied spell. */
export interface CastWait {
  readonly encounter: Encounter;
  readonly casterId: string;
  readonly release: boolean;
}

export type CastWaitState =
  | { readonly kind: 'waiting' }
  /** It happened, did nothing or was dropped: the turn says which. */
  | { readonly kind: 'answered' }
  /** The answer brought a question about the caster's own d20 (Lucky, the Bardic Inspiration die). */
  | { readonly kind: 'question'; readonly offer: HeldRollOffer }
  /** The combat ended. */
  | { readonly kind: 'ended' };

/**
 * Where the wait stands in the combat as it is now. Any combat other than the one of the cast is newer than it. It is over
 * with no `reaction_wait`, or with the action or the bonus action (the reaction, for a release) used where it was not at
 * the cast: a cast that landed may open another wait at once.
 */
export function castWaitState(wait: CastWait, now: Encounter | null): CastWaitState {
  if (!now || now.id !== wait.encounter.id || now.status === EncounterStatus.ENDED) {
    return { kind: 'ended' };
  }
  if (now === wait.encounter) {
    return { kind: 'waiting' };
  }
  const caster = (e: Encounter) => e.combatants.find((c) => c.id === wait.casterId);
  const then = caster(wait.encounter);
  const me = caster(now);
  const offer = me && heldOfferOf(me);
  if (offer) {
    return { kind: 'question', offer };
  }
  const waits = now.reactionWait && !spentSince(then, me, wait.release);
  return { kind: waits ? 'waiting' : 'answered' };
}

/** Whether what the cast costs went from free to used. */
function spentSince(then: Combatant | undefined, me: Combatant | undefined, release: boolean) {
  if (!then || !me) {
    return false;
  }
  if (release) {
    return me.reactionUsed && !then.reactionUsed;
  }
  return (me.actionUsed && !then.actionUsed) || (me.bonusActionUsed && !then.bonusActionUsed);
}

/** How the server's line on the combat starts for the one whose casting waits (`Encounter.reaction_wait`). */
const YOUR_CAST_WAITS = 'A sua conjuração se resolve';

/**
 * A player's release of a readied spell that is held: the server still lists its window, and refuses both answers to it
 * until the wait ends. Read from the combat, so it holds after a reload.
 */
export function releaseWaits(e: Encounter, w: ReactionWindow): boolean {
  return (
    isReadiedWindow(w) &&
    readiedOfWindow(e, w)?.kind === ReadiedKind.SPELL &&
    !!reactionWait(e)?.detail.startsWith(YOUR_CAST_WAITS)
  );
}

const WAITS = `${YOUR_CAST_WAITS} quando ele responder.`;
const NOTHING_SPENT = 'Nada foi gasto até lá.';
const MASTER_NOTHING_SPENT = 'Nada foi gasto até a resposta.';
const MASTER_QUESTION = `A pergunta está em “${SPELL_REACTIONS_TITLE}”, no turno.`;
const UNTITLED = 'Esperando uma resposta';
const ANSWERED = 'A resposta veio';

/** What the card of the wait says. */
export interface CastWaitCard {
  readonly icon: string;
  readonly title: string;
  readonly detail: string;
}

/** The wait of one sheet: nothing until a cast is held, then where it stands in the page's copy of the combat. */
export class CastWaitWatch {
  private readonly wait = signal<CastWait | null>(null);
  /** Whether a cast of this sheet was held: the choosing is over. */
  readonly held = computed(() => this.wait() !== null);
  readonly state = computed(
    () => {
      const w = this.wait();
      return w ? castWaitState(w, this.encounter()) : null;
    },
    {
      equal: (a, b) =>
        a?.kind === b?.kind &&
        (a?.kind === 'question' ? a.offer.holdId : '') ===
          (b?.kind === 'question' ? b.offer.holdId : ''),
    },
  );
  readonly answered = computed(() => this.state()?.kind === 'answered');
  /** The card, or `null` with nothing held, or with the question of the d20 in its place. */
  readonly card = computed((): CastWaitCard | null => {
    const w = this.wait();
    const state = this.state();
    if (!w || !state) {
      return null;
    }
    if (state.kind === 'answered') {
      return {
        icon: 'info',
        title: ANSWERED,
        detail: w.release
          ? 'Volte à sessão para ver como ficou.'
          : 'Volte à sua vez para ver como ficou.',
      };
    }
    if (state.kind !== 'waiting') {
      return null;
    }
    return {
      icon: 'hourglass_top',
      title: this.master ? this.serverTitle(w) : MASTER_WAIT_TITLE,
      detail: this.master ? this.masterLine(w) : w.release ? WAITS : `${WAITS} ${NOTHING_SPENT}`,
    };
  });

  constructor(
    private readonly encounter: () => Encounter | null,
    private readonly master: boolean,
  ) {}

  hold(wait: CastWait): void {
    this.wait.set(wait);
  }

  /** A release spent its slot at the readying. The question is pointed at only when the queue draws that heading: a lone
   * NPC or a player whose answer came to the master has a card without it. */
  private masterLine(w: CastWait): string {
    const asked = reactionCards(this.encounter() ?? w.encounter).some(
      (c) => c.type === 'queue' && c.title === SPELL_REACTIONS_TITLE,
    );
    return [w.release ? '' : MASTER_NOTHING_SPENT, asked ? MASTER_QUESTION : '']
      .filter(Boolean)
      .join(' ');
  }

  /** The master reads who is waited for, as the server writes it. */
  private serverTitle(w: CastWait): string {
    const now = this.encounter();
    return (now && reactionWait(now)?.title) ?? reactionWait(w.encounter)?.title ?? UNTITLED;
  }
}
