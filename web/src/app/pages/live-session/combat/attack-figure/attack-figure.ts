import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { type Attack, DamageFigureKind } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { appPickLine, figureChoices } from '../../../../core/combat/attack-figures';
import { ChoiceRow } from '../../../../shared/choice-row/choice-row';

/** What the chosen attack asks (#1034): the strip of the figures the master may choose, or the line of the app's pick. An
 * attack that asks nothing draws nothing. */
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
        [label]="'Dano de ' + (attack()?.namePt || attack()?.name)"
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
  readonly kindChange = output<DamageFigureKind>();

  protected readonly choices = computed(() => {
    const a = this.attack();
    return a ? figureChoices(a) : [];
  });
  protected readonly pick = computed(() => {
    const a = this.attack();
    return a ? appPickLine(a) : '';
  });
}
