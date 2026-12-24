import { Component, computed, input, output } from '@angular/core';

import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { attackTitle, damageText, rangeText } from '../../../../core/combat/combat-options';
import { cantripLineOf } from '../../../../core/combat/cantrip-line';
import { joinDots, tight } from '../../../../core/format/text';
import { ChoiceRow } from '../../../../shared/choice-row/choice-row';

/** From this many attacks on, the list is chips: the target and the roll stay in view. */
const CHIPS_FROM = 4;

let lines = 0;

/** The NPC's attacks as radio rows (E6-11): "Cimitarra +5" and under it the
 * dice, the type and the reach. Native radios under the cards, so the arrows
 * and screen readers work as in any radio group. With four or more (#1034) they
 * are chips, and one line says the dice of the chosen one. */
@Component({
  selector: 'app-attack-choice',
  imports: [ChoiceRow],
  template: `
    @if (chips().length) {
      <app-choice-row [label]="label()" [choices]="chips()" [value]="selected()" [describedBy]="lineId" (valueChange)="pick.emit($event)" />
      <p class="atks__line" role="status" [id]="lineId">{{ chosenDetail() }}</p>
    } @else {
    <div class="atks" role="radiogroup" [attr.aria-label]="label()">
      @for (a of attacks(); track a.key) {
        <label class="atk">
          <input
            type="radio"
            class="mr-visually-hidden"
            name="npc-attack"
            [value]="a.key"
            [checked]="a.key === selected()"
            (change)="pick.emit(a.key)"
          />
          <span class="atk__dot" aria-hidden="true"></span>
          <span class="atk__text">
            <b class="atk__name">{{ title(a) }}</b>
            <span class="atk__detail">{{ detail(a) }}</span>
            @if (note(a)) {
              <span class="atk__detail">{{ note(a) }}</span>
            }
          </span>
        </label>
      }
    </div>
    }
  `,
  styleUrl: './attack-choice.scss',
})
export class AttackChoice {
  readonly attacks = input.required<readonly Attack[]>();
  readonly selected = input('');
  readonly label = input('Ataque');
  readonly pick = output<string>();

  protected readonly title = attackTitle;
  /** Under the name: "Truque" for a cantrip, then the dice, the type and the reach (the bonus is beside the name). */
  protected readonly detail = (a: Attack) =>
    tight(
      joinDots(
        [cantripLineOf(a).mark, damageText(a) || 'sem dano', rangeText(a, true)].filter(Boolean),
      ),
    );
  /** What a cantrip made with a weapon adds; empty for any other attack. */
  protected readonly note = (a: Attack) => cantripLineOf(a).note;

  protected readonly lineId = `atks-line-${++lines}`;
  protected readonly chips = computed(() =>
    this.attacks().length >= CHIPS_FROM
      ? this.attacks().map((a) => ({ value: a.key, label: attackTitle(a) }))
      : [],
  );
  protected readonly chosenDetail = computed(() => {
    const a = this.attacks().find((x) => x.key === this.selected());
    return a ? joinDots([this.detail(a), this.note(a)].filter(Boolean)) : '';
  });
}
