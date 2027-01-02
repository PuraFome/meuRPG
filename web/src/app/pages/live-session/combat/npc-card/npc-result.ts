import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { DuplicatesLine } from '../duplicates/duplicates-line';
import { HiddenReminder } from '../hidden-reminder/hidden-reminder';
import { BesideNote } from '../theatre/beside-note';
import type { AttackLine } from './pending-damage-card';
import type { resultOf } from './npc-card-view';

/**
 * The d20 just rolled with what it was compared to; the damage it owes comes as content. Once nothing waits it is one line
 * instead. The live region is always there, and with nothing to say the card takes no room.
 */
@Component({
  selector: 'app-npc-result',
  imports: [BesideNote, DuplicatesLine, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    tabindex: '-1',
    '[class.mr-visually-hidden]': '!result() && !line() && !waiting()',
  },
  templateUrl: './npc-result.html',
  styleUrl: './npc-result.scss',
})
export class NpcResult {
  readonly result = input.required<ReturnType<typeof resultOf>>();
  readonly line = input<AttackLine | null>(null);
  readonly waiting = input(false);
  /** Without a map: whom the attack left beside whom. */
  readonly beside = input('');
}

export const NPC_RESULT = [NpcResult, HiddenReminder] as const;
