import { ChangeDetectionStrategy, Component, input } from '@angular/core';

import type { SecondChoice } from '../../../../core/combat/second-creature';
import { ChoiceCards } from '../../casting/choice-cards';

/**
 * "Quem mais é atingido?" (#868): the cards of the second creature of a weapon cantrip. Why the roll waits is said by
 * the roll itself, right above its button. Draws nothing when the server lists nobody.
 */
@Component({
  selector: 'app-second-question',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ChoiceCards],
  template: `
    @if (second().asks()) {
      <app-choice-cards
        [label]="second().label(target())"
        [rows]="second().rows()"
        [chosen]="second().picked()"
        (choose)="second().pick($event)"
      />
    }
  `,
  styleUrl: './second-question.scss',
})
export class SecondQuestion {
  readonly second = input.required<SecondChoice>();
  /** The hit's target, as the question names it. */
  readonly target = input.required<string>();
}
