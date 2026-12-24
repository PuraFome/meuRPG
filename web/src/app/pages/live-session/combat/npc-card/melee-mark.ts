import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type {
  AttackDistanceOption,
  Combatant,
  TargetInReach,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';

/**
 * Without a map (nm-01): the line under "Alvo" of an attack made from beside alone, which lists no distance to pick, while the two
 * are not beside each other yet. `''` for no line.
 */
export function meleeMarkLine(i: {
  /** Everyone in a fight without a map; `null` on a map. */
  readonly fight: readonly Combatant[] | null;
  readonly attack: Attack | null;
  readonly distances: readonly AttackDistanceOption[];
  readonly attacker: Combatant;
  readonly target: TargetInReach | null;
}): string {
  const { attacker, target } = i;
  if (!i.fight || !i.attack?.melee || i.distances.length > 0 || !target) {
    return '';
  }
  const side = i.fight.find((c) => c.id === target.combatantId)?.side;
  // Two of the same side are never read as together: no line promises it.
  if (side === attacker.side || target.beside || attacker.besideIds?.includes(target.combatantId)) {
    return '';
  }
  return `Corpo a corpo: ao rolar, o app marca ${attacker.label} e ${target.label} como juntos.`;
}

/** The line, in a region that is always there, so a change of attack or of target says it. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-melee-mark',
  imports: [MatIconModule],
  template: `@if (text()) {
    <mat-icon aria-hidden="true">join_inner</mat-icon><span>{{ text() }}</span>
  }`,
  styles: `
    :host {
      display: flex;
      align-items: flex-start;
      gap: 6px;
      font-size: var(--mr-font-14);
      line-height: 20px;
    }
    /* Empty, it takes no room; it stays a box in the accessibility tree, as \`.mr-live\` asks. */
    :host:empty {
      position: absolute;
    }
    mat-icon {
      flex: none;
      width: 16px;
      height: 20px;
      font-size: var(--mr-font-16);
      line-height: 20px;
    }
  `,
  host: { class: 'melee', role: 'status' },
})
export class MeleeMark {
  readonly text = input.required<string>();
}
