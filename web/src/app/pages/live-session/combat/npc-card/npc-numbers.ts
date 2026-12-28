import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Creature } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { MasterHides } from '../contest-master/master-hides';
import { statsOf } from './npc-card-view';

/** The card's numbers: hit points, armor class and speed, what was used of the turn, and an NPC's concentration. */
@Component({
  selector: 'app-npc-numbers',
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './npc-numbers.html',
  styleUrl: './npc-numbers.scss',
})
export class NpcNumbers {
  readonly subject = input.required<Combatant>();
  readonly theatre = input(false);
  readonly block = input<Pick<Creature, 'hover'> | null>(null);
  /** The "Ação" chip, which a Multiattack words. */
  readonly actionChip = input.required<{ readonly used: boolean; readonly word: string }>();
  readonly npc = input(false);
  /** The offer form is open under the stats: screen readers keep them, the eye does not. */
  readonly covered = input(false);

  protected readonly stats = computed(() => statsOf(this.subject(), this.theatre(), this.block()));
  private readonly hides = inject(MasterHides);
  /** The four chips of the turn: a surprised creature has none of them (SRD 5.1, Surprise). */
  protected readonly chips = computed(() => {
    const c = this.subject();
    const surprised = this.hides.isSurprised(c.id);
    const chip = (name: string, used: boolean, word: string) => ({
      name,
      used: surprised || used,
      word: surprised ? 'Indisponível' : word,
    });
    const spent = (used: boolean) => (used ? 'Usada' : 'Disponível');
    return [
      chip('Ação', this.actionChip().used, this.actionChip().word),
      chip('Ação bônus', c.bonusActionUsed, spent(c.bonusActionUsed)),
      chip('Reação', c.reactionUsed, spent(c.reactionUsed)),
      chip('Movimento', c.movementLeftFt <= 0, this.stats().movement),
    ];
  });
}
