import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatViewReads } from './combat-view-reads';
import { LegendaryNote } from './legendary-card/legendary-note';
import { NpcCard } from './npc-card/npc-card';
import { OfferPanel } from './theatre/offer-panel';

/** The card of the NPC on turn on the master's screen, with the offer's form and the legendary note in its slots. */
@Component({
  selector: 'app-combat-master-npc',
  imports: [NpcCard, LegendaryNote, OfferPanel],
  templateUrl: './combat-master-npc.html',
  styleUrl: './combat-master-npc.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatMasterNpc {
  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'campaignId'
        | 'options'
        | 'state'
        | 'laptop'
        | 'theatre'
        | 'reactionStopped'
        | 'rechargeRolls'
        | 'busy'
        | 'offers'
        | 'sheets'
        | 'rage'
        | 'npcCardOn'
      >
    >();
  readonly encounter = input.required<Encounter>();

  readonly settled = output<void>();
}
