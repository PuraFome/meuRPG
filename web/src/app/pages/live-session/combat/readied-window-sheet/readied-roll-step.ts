import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';

import { modeWord, orNormal } from '../../../../core/combat/roll-mode';
import type { ReleaseChosen, ReleaseRoll } from '../../../../core/combat/release-roll';
import type { ExtraDiceState } from '../../../../core/effects/extra-dice-state';
import { ChosenRow } from '../../../../shared/chosen-row/chosen-row';
import { MultiRoll } from '../../../../shared/multi-roll/multi-roll';
import { RollPicker } from '../../../../shared/roll-picker/roll-picker';
import { ExtraDice } from '../../effects/extra-dice/extra-dice';
import { D20_PAIR_FIELDS } from '../attack-sheet/attack-sheet-view';
import { extrasSum, typedExtrasOf, typedFormulaOf } from '../attack-sheet/typed-extras';
import { SourceRows } from '../roll-mode/source-rows';

/**
 * Step 2 of the window of a readied action (#938, boards 938-01 to 938-03): the line of what is released and the dice, typed or rolled
 * in the app, with "Voltar" beside the confirm button. It sends nothing itself.
 */
@Component({
  selector: 'app-readied-roll-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ChosenRow, ExtraDice, MultiRoll, RollPicker, SourceRows],
  templateUrl: './readied-roll-step.html',
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-3);
    }
  `,
})
export class ReadiedRollStep {
  readonly roll = input.required<ReleaseRoll>();
  readonly chosen = input<ReleaseChosen | null>(null);
  /** The dice an effect adds to the attack roll; the window holds them, as its refusal fills them. */
  readonly extra = input.required<ExtraDiceState>();
  readonly canApp = input(false);
  readonly canType = input(false);
  readonly preferApp = input(false);
  readonly busy = input(false);

  /** "Rolar no app". */
  readonly app = output<void>();
  /** The d20, its pair or the pool's sum, as typed. */
  readonly typed = output<readonly number[]>();
  readonly back = output<void>();

  protected readonly typing = signal(false);
  protected readonly d20Fields = D20_PAIR_FIELDS;
  private readonly typedExtras = computed(() =>
    typedExtrasOf(this.extra().fields(), this.extra().faces()),
  );
  protected readonly hasExtras = computed(() => this.extra().fields().length > 0);
  protected readonly extrasPending = computed(
    () => this.hasExtras() && this.typedExtras() === null,
  );
  /** The attack bonus with the typed extra dice, for the total of the two d20. */
  protected readonly pairModifier = computed(() => {
    const roll = this.roll();
    return (roll.kind === 'attack' ? roll.bonus : 0) + extrasSum(this.typedExtras());
  });
  protected readonly typedFormula = (d20: number): { text: string; total: number } | null => {
    const roll = this.roll();
    const extras = this.typedExtras();
    return roll.kind === 'attack' && extras ? typedFormulaOf(d20, roll.bonus, extras) : null;
  };
  /** The plain suggestion, when the server lists no circumstance behind it. */
  protected readonly modeNote = computed(() => {
    const roll = this.roll();
    return roll.kind === 'attack' && roll.faces === 2 && roll.sources.length === 0
      ? `O app sugere ${modeWord(orNormal(roll.mode)).toLowerCase()}.`
      : '';
  });
  protected readonly modeLabel = computed(() => {
    const roll = this.roll();
    return roll.kind === 'attack'
      ? `Por que o app sugere ${modeWord(roll.mode).toLowerCase()}`
      : '';
  });
}
