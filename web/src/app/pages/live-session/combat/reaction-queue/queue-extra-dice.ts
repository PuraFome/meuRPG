import { signal } from '@angular/core';

import {
  EffectRollKind,
  type LastingEffect,
} from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import { dieFields, rollDiceOf } from '../../../../core/effects/effects';
import { ExtraDiceState } from '../../../../core/effects/extra-dice-state';

/** The dice effects add to a save the master types on a card of the queue, with the card's window. */
export class QueueExtraDice extends ExtraDiceState {
  /** The window the dice are asked for. */
  readonly window = signal('');

  /** The master types the concentration save of his creature: the dice of its effects are asked with the d20. */
  askSave(windowId: string, effects: readonly LastingEffect[] | undefined): void {
    if (this.window() !== windowId) {
      this.asked.set(dieFields(rollDiceOf(effects, EffectRollKind.SAVE)));
      this.window.set(windowId);
    }
  }
}
