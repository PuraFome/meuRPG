import { Directive, type InputSignal } from '@angular/core';

import type { Encounter, ReactionWindow } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { autoPassText, rollingText } from '../../../../core/combat/reaction-autopass';
import { zoneCasterLabel } from '../../../../core/effects/zone-save';
import type { RollField } from '../../../../shared/multi-roll/multi-roll';
import { totalWithExtras } from '../attack-sheet/typed-extras';
import { QueueExtraDice } from './queue-extra-dice';
import {
  bonusWord,
  concentrationBonus,
  concentrationDice,
  concentrationMasterText,
  concentrationMode,
  concentrationModeLine,
  concentrationRule,
  concentrationTitle,
  effectSaveAbility,
  effectSaveBonus,
  effectSaveByRule,
  effectSaveMode,
  effectSavePairHint,
  effectSaveRule,
  effectSaveSkippable,
  effectSaveText,
  effectSaveTitle,
  effectSaveWho,
  zoneIdOf,
  rebukeAggressor,
  rebukeBonus,
  rebukeModifier,
  rebukeText,
  rebukeTitle,
} from './reaction-queue-text';

/** What the cards of the master's queue say (`reaction-queue-text.ts`), under the names its template reads. */
@Directive()
export abstract class ReactionQueueWords {
  abstract readonly encounter: InputSignal<Encounter>;

  /** The d4 an effect adds to a typed save: of the effects on the creature, or as the server's refusal said. */
  protected readonly extra = new QueueExtraDice();
  /** The live total of a typed concentration save, the dice of its effects counted. */
  protected concentrationTotal(w: ReactionWindow) {
    return totalWithExtras(this.extra.of(w.id), concentrationBonus(w));
  }

  protected readonly autoText = autoPassText;
  protected readonly rollingText = rollingText;

  /** The two d20 of an effect save with advantage or disadvantage, in the order they are rolled. */
  protected readonly pair: readonly RollField[] = [
    { key: 'd20-1', label: 'Primeiro d20', min: 1, max: 20 },
    { key: 'd20-2', label: 'Segundo d20', min: 1, max: 20 },
  ];

  // What the cards say (`reaction-queue-text.ts`), under the names the template reads.
  protected readonly effectSaveMode = effectSaveMode;
  protected readonly effectSavePairHint = effectSavePairHint;
  protected readonly effectSaveAbility = effectSaveAbility;
  protected effectSaveTitle(w: ReactionWindow): string {
    return effectSaveTitle(w, zoneCasterLabel(this.encounter(), zoneIdOf(w)));
  }
  protected readonly effectSaveText = effectSaveText;
  protected readonly effectSaveRule = effectSaveRule;
  protected readonly effectSaveWho = effectSaveWho;
  protected readonly effectSaveBonus = effectSaveBonus;
  protected readonly effectSaveByRule = effectSaveByRule;
  protected readonly effectSaveSkippable = effectSaveSkippable;
  protected readonly rebukeTitle = rebukeTitle;
  protected readonly rebukeAggressor = rebukeAggressor;
  protected readonly rebukeText = rebukeText;
  protected readonly rebukeBonus = rebukeBonus;
  protected readonly rebukeModifier = rebukeModifier;
  protected readonly concentrationTitle = concentrationTitle;
  protected readonly concentrationMasterText = concentrationMasterText;
  /** What the effects on a window's reactor put on it, as the master reads them. */
  protected reactorEffects(w: ReactionWindow) {
    return this.encounter().combatants.find((c) => c.id === w.reactorId)?.effects;
  }
  protected concentrationRule(w: ReactionWindow): string {
    return concentrationRule(w, this.reactorEffects(w));
  }
  protected readonly concentrationMode = concentrationMode;
  protected readonly concentrationDice = concentrationDice;
  protected readonly concentrationModeLine = concentrationModeLine;
  protected readonly concentrationBonus = concentrationBonus;
  protected readonly bonusWord = bonusWord;
}
