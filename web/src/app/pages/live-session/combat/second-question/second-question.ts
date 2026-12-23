import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { SECOND_MISSING, type SecondChoice } from '../../../../core/combat/second-creature';
import { ChoiceCards } from '../../casting/choice-cards';

/**
 * "Quem mais é atingido?" (#868): the cards of the second creature of a weapon cantrip and, while nothing is chosen, why
 * the roll waits (the roll's button points at the line by `whyId`). Draws nothing when the server lists nobody.
 */
@Component({
  selector: 'app-second-question',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ChoiceCards, MatIconModule],
  template: `
    @if (second().asks()) {
      <app-choice-cards
        [label]="second().label(target())"
        [rows]="second().rows()"
        [chosen]="second().picked()"
        (choose)="second().pick($event)"
      />
      <p class="why" [id]="whyId()" role="status" [class.mr-visually-hidden]="!second().missing()">
        @if (second().missing()) {
          <mat-icon aria-hidden="true">block</mat-icon><span>{{ missing }}</span>
        }
      </p>
    }
  `,
  styleUrl: './second-question.scss',
})
export class SecondQuestion {
  readonly second = input.required<SecondChoice>();
  /** The hit's target, as the question names it. */
  readonly target = input.required<string>();
  readonly whyId = input.required<string>();
  protected readonly missing = SECOND_MISSING;
}
