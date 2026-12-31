import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { DuplicatesLine } from '../duplicates/duplicates-line';
import { HiddenReminder } from '../hidden-reminder/hidden-reminder';
import { BesideNote } from '../theatre/beside-note';
import type { resultOf } from './npc-card-view';

/** The d20 just rolled with what it was compared to; the damage it owes comes as content. */
@Component({
  selector: 'app-npc-result',
  imports: [BesideNote, DuplicatesLine, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './npc-result.html',
  styleUrl: './npc-result.scss',
})
export class NpcResult {
  readonly result = input.required<NonNullable<ReturnType<typeof resultOf>>>();
  /** Without a map: whom the attack left beside whom. */
  readonly beside = input('');
}

export const NPC_RESULT = [NpcResult, HiddenReminder] as const;
