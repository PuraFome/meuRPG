import { ChangeDetectionStrategy, Component, computed, input, model, output } from '@angular/core';

import type { PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { type SecondChoice, cantripNames } from '../../../../core/combat/second-creature';
import { MultiRoll, type RollField } from '../../../../shared/multi-roll/multi-roll';
import { RollPicker } from '../../../../shared/roll-picker/roll-picker';
import { SecondQuestion } from '../second-question/second-question';

/** What the card says of the dice of a damage still to roll. */
export interface DamageRollForm {
  readonly p: PendingDamage;
  readonly target: string;
  readonly range: { readonly min: number; readonly max: number };
  readonly modifier: number;
  readonly fixedText: string;
  readonly label: string;
  readonly typedHint: string;
  /** "Dano total" and "Rolar dano", or the words of a healing. */
  readonly totalNote: string;
  readonly rollWord: string;
}

/** The roll of an NPC's damage from the master's list; with a second creature to pick, the same question the attacker's
 * sheet asks comes first (#868). */
@Component({
  selector: 'app-damage-roll',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MultiRoll, RollPicker, SecondQuestion],
  template: `
    @if (second().asks()) {
      <app-second-question [second]="second()" [target]="it().target" />
      <app-multi-roll
        [fields]="fields()"
        [modifier]="it().modifier"
        totalNote="Dano total"
        [note]="second().note(it().modifier, it().target, '')"
        [(typing)]="typing"
        appLabel="Rolar dano no app"
        [outlined]="true"
        [typeLink]="true"
        [busy]="busy()"
        [reason]="second().reason()"
        [reasonId]="whyId()"
        [blocked]="second().missing()"
        [describedBy]="second().describedBy(whyId())"
        (app)="app.emit()"
        (typed)="typed.emit({ sum: $event[0], secondSum: $event[1] })"
      />
    } @else {
      <app-roll-picker
        [canType]="true"
        [outlined]="true"
        [min]="it().range.min"
        [max]="it().range.max"
        [modifier]="it().modifier"
        [fixedText]="it().fixedText"
        [(typing)]="typing"
        [label]="it().label"
        [hint]="it().typedHint"
        [totalNote]="it().totalNote"
        [appLabel]="it().rollWord"
        [busy]="busy()"
        (app)="app.emit()"
        (typed)="typed.emit({ sum: $event })"
      />
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class DamageRoll {
  readonly it = input.required<DamageRollForm>();
  readonly second = input.required<SecondChoice>();
  readonly busy = input(false);
  readonly typing = model(false);
  readonly app = output<void>();
  readonly typed = output<{ sum: number; secondSum?: number }>();

  protected readonly whyId = computed(() => `second-why-${this.it().p.id}`);
  /** The hit's sum, then the second creature's. */
  protected readonly fields = computed<readonly RollField[]>(() => {
    const it = this.it();
    const own: RollField = {
      key: 'sum',
      label: it.label,
      hint: it.typedHint,
      min: it.range.min,
      max: it.range.max,
    };
    // The weapon's row is named as the attack line is, "<spell> com <weapon>", as the sheet reads it.
    const line = (it.p.parts ?? []).find((x) => !x.auto && !x.choosable)?.labelPt;
    // The server's `action_name_pt` is the spell's whole name already: it is not cut.
    const spell = line ? cantripNames(line).spell : it.p.actionNamePt || 'Truque';
    const second = this.second().field(spell);
    return second ? [own, second] : [own];
  });
}
