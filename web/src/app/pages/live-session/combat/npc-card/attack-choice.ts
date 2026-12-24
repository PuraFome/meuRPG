import { Component, input, output } from '@angular/core';

import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { attackDetail, attackTitle } from '../../../../core/combat/combat-options';
import { cantripLineOf } from '../../../../core/combat/cantrip-line';
import { joinDots } from '../../../../core/format/text';

/** The NPC's attacks as radio rows (E6-11): "Cimitarra +5" and under it the
 * dice, the type and the reach. Native radios under the cards, so the arrows
 * and screen readers work as in any radio group. */
@Component({
  selector: 'app-attack-choice',
  template: `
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
    joinDots(
      [cantripLineOf(a).mark, ...attackDetail(a, true).split(/\s·\s/).slice(1)].filter(Boolean),
    );
  /** What a cantrip made with a weapon adds; empty for any other attack. */
  protected readonly note = (a: Attack) => cantripLineOf(a).note;
}
