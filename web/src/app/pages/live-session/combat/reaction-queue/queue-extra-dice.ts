import { signal } from '@angular/core';

import {
  EffectRollKind,
  type LastingEffect,
} from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import { dieFields, rollDiceOf } from '../../../../core/effects/effects';
import { ExtraDiceState } from '../../../../core/effects/extra-dice-state';

/** The dice effects add to the saves the master types on the cards of the queue, each window with its own. */
export class QueueExtraDice {
  private readonly windows = new Map<string, ExtraDiceState>();
  /** The windows whose concentration save the master is typing. */
  private readonly typing = signal<ReadonlySet<string>>(new Set());

  of(windowId: string): ExtraDiceState {
    const state = this.windows.get(windowId) ?? new ExtraDiceState();
    this.windows.set(windowId, state);
    return state;
  }

  /** The master types the concentration save of his creature: the dice of its effects are asked with the d20. */
  askSave(windowId: string): void {
    this.typing.update((ids) => new Set(ids).add(windowId));
  }

  /** The fields of the saves being typed follow the effects as they are now. */
  follow(effectsOf: (windowId: string) => readonly LastingEffect[] | undefined): void {
    for (const id of this.typing()) {
      this.of(id).seed(dieFields(rollDiceOf(effectsOf(id), EffectRollKind.SAVE)));
    }
  }
}
