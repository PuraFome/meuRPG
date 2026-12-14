import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { BeastTraits } from '../../../shared/wild-shape/beast-traits';
import { EconomyMark } from '../../../shared/economy-shapes/economy-shapes';
import { ActionGroups } from './action-groups/action-groups';
import type { CombatViewReads } from './combat-view-reads';
import { CreatureBlock } from './creature-turn/creature-block';
import { CuttingWordsRow } from './cutting-words/cutting-words-row';
import { DeathSaves } from './death-saves/death-saves';
import { TargetBar } from './target-mode/target-bar';

/** What the actions rail holds: a creature's blocks, the death saves, the action tabs, or off turn the reaction. */
@Component({
  selector: 'app-combat-actions',
  imports: [
    ActionGroups,
    BeastTraits,
    CreatureBlock,
    CuttingWordsRow,
    DeathSaves,
    EconomyMark,
    TargetBar,
  ],
  templateUrl: './combat-actions.html',
  styleUrl: './combat-actions.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CombatActions {
  readonly reads =
    input.required<
      Pick<
        CombatViewReads,
        | 'acting'
        | 'actionNote'
        | 'attacksLeft'
        | 'attacksPerAction'
        | 'beastBlock'
        | 'busy'
        | 'campaignId'
        | 'contest'
        | 'contestAttacks'
        | 'contestFacts'
        | 'creatureLocked'
        | 'creatureOptions'
        | 'creaturePending'
        | 'creatureTab'
        | 'creatureTrapNotes'
        | 'cuttingWindow'
        | 'deaths'
        | 'deathsHidden'
        | 'diceMode'
        | 'dicePreference'
        | 'familiar'
        | 'gearFlow'
        | 'items'
        | 'laptop'
        | 'moves'
        | 'myTurn'
        | 'offRail'
        | 'offReaction'
        | 'options'
        | 'own'
        | 'ownDown'
        | 'ownPendingRoll'
        | 'ownSlots'
        | 'ownVitals'
        | 'sheets'
        | 'spellDetails'
        | 'stay'
        | 'targeting'
        | 'theatre'
        | 'waiting'
        | 'wild'
      >
    >();
  readonly encounter = input.required<Encounter>();

  readonly nextTurn = output<void>();
  readonly rollCreatureDamage = output<string>();
  readonly openCreatureAttack = output<{ id: string; key: string; asReaction: boolean }>();
  readonly creatureAction = output<{ id: string; key: string }>();
  readonly standUpCreature = output<string>();
  readonly standUp = output<void>();
  readonly openAttack = output<string>();
  readonly openExtraAttack = output<string>();
  readonly takeExtra = output<string>();
  readonly askFamiliarEyes = output<void>();
  readonly useFeature = output<string>();
  readonly useRage = output<{ readonly key: string; readonly frenzy: boolean }>();
  readonly standardAction = output<string>();
  readonly rollPendingDamage = output<void>();
  readonly leaveForm = output<void>();
  readonly stayForm = output<void>();
}
