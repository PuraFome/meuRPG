import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import type { Combatant, TargetInReach } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { downWord } from '../../../../core/combat/combat-view';
import { joinDots } from '../../../../core/format/text';
import { SqueezedMark } from '../squeezed-mark/squeezed-mark';
import { coverNoteOf, distanceText } from './npc-card-view';

/**
 * The words of a target of the "Alvo" field: the name, who is down, the distance and the cover. With `combatants` it also says "Espremido",
 * with no icon: the closed field's value is its text, where an icon's name would be read as a word.
 */
@Component({
  selector: 'app-aim-words',
  imports: [SqueezedMark],
  template: `
    {{ words() }}
    @if (combatants(); as all) {
      <app-squeezed-mark [plain]="true" [combatants]="all" [who]="who()" />
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AimWords {
  readonly targets = input.required<readonly TargetInReach[]>();
  /** The combatant of the target to word. */
  readonly who = input.required<string>();
  readonly combatants = input<readonly Combatant[] | null>(null);

  protected readonly words = computed(() => {
    const t = this.targets().find((x) => x.combatantId === this.who());
    if (!t) {
      return '';
    }
    const distance = distanceText(t.distanceFt, t.tooFar);
    const name = joinDots([t.label, downWord(t), distance].filter(Boolean));
    return `${name}${coverNoteOf(t)}`;
  });
}
