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
import { AttackSaysMore } from './attack-says-more';

/** What the chosen attack asks (#1034): the strip of the figures the master may choose, the line of the app's pick (a
 * swarm's half, or a throw at the chosen target), and for the master that the text says more (#1637). An attack that asks nothing draws nothing. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-attack-figure',
  imports: [AttackSaysMore, ChoiceRow, MatIconModule],
  host: { '[class.fig--none]': '!choices().length && !pick() && !saysMore()' },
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
    @if (saysMore(); as said) {
      <app-attack-says-more [attack]="said" [campaignId]="campaignId()" [creatureKey]="creatureKey()" />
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
  /** The campaign, to read the text of an attack that says more: the master's alone, `''` draws nothing of it. */
  readonly campaignId = input('');
  readonly creatureKey = input('');

  protected readonly saysMore = computed(() => {
    const a = this.attack();
    return this.campaignId() && a?.textSaysMore ? a : null;
  });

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
