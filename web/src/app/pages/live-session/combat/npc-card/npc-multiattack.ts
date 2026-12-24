import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatSelectModule } from '@angular/material/select';

import type { MultiattackTurn } from './multiattack';

/** The "Ataques múltiplos" of the NPC's card: its routine (a select when the creature has two), how many attacks were made and the way to end them. */
@Component({
  selector: 'app-npc-multiattack',
  imports: [MatButtonModule, MatFormFieldModule, MatIconModule, MatSelectModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './npc-multiattack.html',
  styleUrls: ['./npc-offer.scss', './npc-multiattack.scss'],
})
export class NpcMultiattack {
  readonly turn = input.required<MultiattackTurn>();
}
