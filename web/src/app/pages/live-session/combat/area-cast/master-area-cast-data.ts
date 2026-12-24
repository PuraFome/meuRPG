import type { Combatant, SpellTargets } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { ActionEconomy } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { SlotRow } from '../../../../core/combat/cast-flow';
import type { SlotRef } from '../../../../core/combat/combat-client-types';
import type { CombatState } from '../../../../core/combat/combat-state';
import type { CastMapData, CastRelease } from '../cast-sheet/cast-sheet';

/** What the page hands the master's area cast. */
export interface MasterAreaCastData {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly caster: Combatant;
  readonly spellKey: string;
  /** The source of the grant the NPC has the spell through; `''` for a spell of its classes. */
  readonly grantedBy?: string;
  readonly name: string;
  /** 0 for a cantrip. */
  readonly level: number;
  /** The slot the NPC casts with when the dialog opens, spent from the slots counted on the combatant; `null` for a cantrip and for a leveled spell the NPC has through a grant that allows no slot. */
  readonly slot: SlotRef | null;
  /** The NPC's slots to pick from; empty or absent for a cantrip, a grant and a release. */
  readonly slotRows?: readonly SlotRow[];
  readonly economy: ActionEconomy;
  readonly targets: SpellTargets;
  readonly map: CastMapData;
  readonly state: CombatState;
  /** The master releases a readied spell for the player: the slot is the held one (`slot` is `null`), the band says what was prepared. */
  readonly release?: CastRelease;
}
