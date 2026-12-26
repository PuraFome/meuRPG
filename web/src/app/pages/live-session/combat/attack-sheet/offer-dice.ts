import {
  ElementRef,
  Injector,
  type Signal,
  effect,
  inject,
  signal,
  untracked,
} from '@angular/core';

import type { CombatClient } from '../../../../core/combat/combat-client';
import { d20Count } from '../../../../core/combat/roll-mode';
import { askDice, diceAsked, typedDice } from '../readied-window-sheet/readied-ask-dice';
import type { AttackState } from './attack-state';

/**
 * The d20 the sheet asks now. On an opportunity attack a change of that number, whatever brought it (a read of the fight, the
 * read after a refusal), keeps what was typed and says what is asked. Called in an injection context.
 */
export function askedDice(s: AttackState, count: () => 1 | 2): Signal<1 | 2> {
  const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  const injector = inject(Injector);
  const asked = signal(count());
  effect(() => {
    const now = count();
    untracked(() => {
      if (now === asked()) {
        return;
      }
      // The old fields are still drawn here: they change with `asked`.
      // Only at the roll step: a held question (Lucky, Inspiration) has fields of its own, for a d20 already rolled.
      if (s.data.opportunity && s.stage() === 'roll' && typedDice(host)) {
        s.error.set(askDice(now, host, injector));
      }
      asked.set(now);
    });
  });
  return asked.asReadonly();
}

/**
 * The roll of an opportunity attack was refused for the number of d20: the mode is no longer the one the offer said. The
 * fight is read again, so the sheet asks the dice the offer says now (`askedDice`). `false` when the fight could not be
 * read or does not say that number: the refusal keeps its own words.
 */
export async function askOfferDice(
  s: AttackState,
  api: Pick<CombatClient, 'turn'>,
  count: 1 | 2,
): Promise<boolean> {
  const { campaignId, state, opportunity, attack } = s.data;
  const fresh = await api.turn.get(campaignId).catch(() => null);
  const offered = fresh?.opportunityOffers
    .find((o) => o.id === opportunity?.offerId)
    ?.attacks.find((a) => a.key === attack.key);
  if (!fresh || !offered || d20Count(offered.rollMode) !== count) {
    return false;
  }
  state.apply(fresh);
  // Also when the number had already changed, during the send.
  s.error.set(diceAsked(count));
  return true;
}
