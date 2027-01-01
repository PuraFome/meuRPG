import { computed, effect } from '@angular/core';

import type { ReactionWindow } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { EffectRollKind } from '../../../../../gen/meurpg/play/v1/lasting_effects_pb';
import type { CombatState } from '../../../../core/combat/combat-state';
import {
  type ConcentrationMode,
  concentrationMode,
  concentrationModeLine,
} from '../../../../core/combat/reactions';
import { dieFields, rollDiceOf, saveBonusNames, signed } from '../../../../core/effects/effects';
import { latestWindow } from '../../../../core/combat/wait-age';
import type { FavorSpend } from '../../../../core/play/favor-spend';
import type { RollField } from '../../../../shared/multi-roll/multi-roll';
import { totalWithExtras } from '../attack-sheet/typed-extras';
import type { ReactionFlow } from './reaction-flow';

/** What the question reads from the sheet that builds it. */
export interface ConcentrationQuestionHost {
  readonly asked: () => ReactionWindow;
  readonly state: CombatState;
  readonly fav: FavorSpend;
  readonly flow: ReactionFlow;
}

/** The concentration save as the reaction sheet asks it: the mode and how many d20, the modifier with the flat bonuses that are
 * part of it, and the dice an effect adds. */
export class ConcentrationQuestion {
  readonly pair: readonly RollField[] = [
    { key: 'd20-1', label: 'Primeiro d20', min: 1, max: 20 },
    { key: 'd20-2', label: 'Segundo d20', min: 1, max: 20 },
  ];

  constructor(private readonly host: ConcentrationQuestionHost) {
    // While the save is typed, the fields are those of the effects as they are now.
    effect(() => {
      if (host.flow.typingSave()) {
        host.flow.extra.seed(dieFields(rollDiceOf(this.effects(), EffectRollKind.SAVE)));
      }
    });
  }

  /** The prompt as the combat has it now, so the modifier is of the same moment as the effects named beside it. */
  private readonly prompt = computed(() => {
    const p = latestWindow(this.host.state.encounter(), this.host.asked()).prompt;
    return p.case === 'concentrationSave' ? p.value : null;
  });

  /** What the effects the reader was sent put on the creature that saves. */
  private readonly effects = computed(
    () =>
      this.host.state.encounter()?.combatants.find((c) => c.id === this.host.asked().reactorId)
        ?.effects,
  );

  /** The mode of the save the server will roll with, and the d20 a typed answer takes. */
  readonly mode = computed<ConcentrationMode>(() => {
    // With the Inspiração ticked the save is rolled with the mode it gives, and a typed answer takes that many d20.
    const given = this.host.fav.mode();
    if (given !== null) {
      return given === RollMode.ADVANTAGE
        ? 'advantage'
        : given === RollMode.DISADVANTAGE
          ? 'disadvantage'
          : 'normal';
    }
    const p = this.prompt();
    return p ? concentrationMode(p) : 'normal';
  });
  readonly dice = computed(() => (this.mode() === 'normal' ? 1 : 2));
  readonly modeText = computed(() => {
    const p = this.prompt();
    // Ticked, the Inspiração decides the mode and the line says how: it only reads, the box is the way back.
    return this.host.fav.lock()?.line ?? (p ? concentrationModeLine(p) : '');
  });
  readonly bonus = computed(() => {
    const p = this.prompt();
    return p?.bonusKnown ? p.saveBonus : 0;
  });
  /** "Seu modificador: +5. Inclui Marca de Nanquim +3."; empty when the app does not know the modifier. */
  readonly modifierText = computed(() => {
    const p = this.prompt();
    if (!p?.bonusKnown) {
      return '';
    }
    const names = saveBonusNames(this.effects());
    const included = names.length > 0 ? ` Inclui ${names.join(', ')}.` : '';
    return `Seu modificador: ${signed(p.saveBonus)}.${included}`;
  });

  readonly total = computed(() => totalWithExtras(this.host.flow.extra, this.bonus()));

  /** "Digitar o resultado": every die is asked at once, those of the effects the reader was sent included. A die of an effect it
   * was not sent is learned from the server's refusal. */
  type(): void {
    this.host.flow.typingSave.set(true);
  }
}
