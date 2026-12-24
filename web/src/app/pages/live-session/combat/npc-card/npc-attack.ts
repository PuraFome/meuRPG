import type { Encounter, TargetInReach } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import type { AttackDie, ModeChoice, PairDie } from '../../../../core/combat/combat-client-types';
import type { DistanceRow } from '../../../../core/combat/reach-mark';
import { combatSubject, RULE_CANCELLED } from '../../../../core/combat/rule-warning';
import type { MasterWarning } from '../../../../shared/rule-warning/master-warning';

export { RULE_CANCELLED };

/** What the NPC card picked for one attack roll. */
export interface NpcAttack {
  readonly campaignId: string;
  readonly encounter: Encounter;
  readonly attackerId: string;
  readonly attack: Attack;
  readonly targets: readonly TargetInReach[];
  readonly target: string;
  readonly die: AttackDie | PairDie;
  readonly mode: ModeChoice | undefined;
  /** Without a map: how far the target is, as the card shows it. */
  readonly distance?: DistanceRow | null;
  readonly key: string;
}

/** The NPC's attack roll, with the master's warning: `RULE_CANCELLED` when the master reads it and gives up. */
export function sendNpcAttack(warning: MasterWarning, api: CombatClient, a: NpcAttack) {
  return warning.send(
    () =>
      combatSubject(a.encounter, a.attackerId, a.attack.name, {
        targets: a.targets,
        beyondFt: () => a.distance?.beyondFt,
      }),
    a.key,
    (confirmedRules, key) => {
      const base = [
        a.campaignId,
        a.encounter.id,
        a.attackerId,
        a.attack.key,
        a.target,
        a.die,
        key,
        false,
        '',
        a.mode,
      ] as const;
      const effects = {
        ...(a.distance ? { distance: a.distance.value } : {}),
        ...(confirmedRules ? { confirmedRules } : {}),
      };
      return confirmedRules || a.distance
        ? api.attacks.rollAttack(...base, '', effects)
        : api.attacks.rollAttack(...base);
    },
  );
}
