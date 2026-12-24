import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { type Attack, DamageFigureKind } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import {
  appPickLine,
  figureChoices,
  figureGroupName,
  thrownLine,
  withFigure,
} from '../../../../core/combat/attack-figures';
import { ChoiceRow } from '../../../../shared/choice-row/choice-row';

/** What the chosen attack asks (#1034): the strip of the figures the master may choose, and the line of the app's pick (a
 * swarm's half, or a throw at the chosen target). An attack that asks nothing draws nothing. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-attack-figure',
  imports: [ChoiceRow, MatIconModule],
  host: { '[class.fig--none]': '!choices().length && !pick()' },
  styleUrl: './attack-figure.scss',
  template: `
    @if (choices().length) {
      <app-choice-row
        variant="strip"
        [fit]="true"
        [label]="name()"
        [choices]="choices()"
        [value]="kind()"
        (valueChange)="kindChange.emit($event)"
      />
    }
    @if (pick(); as line) {
      <p class="fig__pick"><mat-icon aria-hidden="true">info</mat-icon>{{ line }}</p>
    }
  `,
})
export class AttackFigure {
  readonly attack = input.required<Attack | null>();
  readonly kind = input.required<DamageFigureKind>();
  /** Who attacks, for the strip's name. */
  readonly who = input('');
  /** The chosen target is one the server marks as a throw. */
  readonly thrown = input(false);
  readonly kindChange = output<DamageFigureKind>();

  protected readonly choices = computed(() => {
    const a = this.attack();
    return a ? figureChoices(a) : [];
  });
  protected readonly pick = computed(() => {
    const a = this.attack();
    return a ? appPickLine(a) || thrownLine(withFigure(a, this.kind()), this.thrown()) : '';
  });
  protected readonly name = computed(() => {
    const a = this.attack();
    return a ? figureGroupName(a, this.who()) : '';
  });
}
