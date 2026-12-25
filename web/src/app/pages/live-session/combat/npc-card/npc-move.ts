import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  type WritableSignal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant, Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { JumpLimits } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import type { CombatState } from '../../../../core/combat/combat-state';
import { MasterSpend } from '../theatre/master-spend';
import { NpcStandUp } from './npc-stand';

/** "Levantar-se" of a prone one and, without a map, the master's "Movimento": drawn in the card, or in the rail on a wide screen. */
@Component({
  selector: 'app-npc-move',
  imports: [MasterSpend, MatButtonModule, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './npc-move.html',
  styleUrls: ['./npc-offer.scss', './npc-move.scss'],
})
export class NpcMove {
  private readonly api = inject(CombatClient);

  readonly campaignId = input.required<string>();
  readonly encounter = input.required<Encounter>();
  readonly subject = input.required<Combatant>();
  readonly state = input.required<CombatState>();
  readonly theatre = input(false);
  readonly down = input(false);
  readonly jumps = input<JumpLimits | null | undefined>(null);
  /** The card's call in flight, which standing up shares with the roll, and where its refusal goes: without a map a
   * line of its own, drawn here; on a map the card's, drawn at the card's end. */
  readonly busy = input.required<WritableSignal<boolean>>();
  readonly turnBusy = input(false);
  readonly error = input.required<WritableSignal<string>>();

  protected readonly stand: NpcStandUp = new NpcStandUp({
    api: this.api,
    campaignId: () => this.campaignId(),
    encounter: () => this.encounter(),
    subject: () => this.subject(),
    state: () => this.state(),
    busy: () => this.busy(),
    turnBusy: () => this.turnBusy(),
    error: () => this.error(),
  });
}
