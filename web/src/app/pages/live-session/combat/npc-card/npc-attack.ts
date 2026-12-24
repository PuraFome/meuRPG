import type { Encounter, TargetInReach } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Attack, DamageFigureKind } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import type { AttackDie, ModeChoice, PairDie } from '../../../../core/combat/combat-client-types';
import type { ActionKey } from '../../../../core/connect/idempotency';
import type { DistanceRow } from '../../../../core/combat/reach-mark';
import { combatSubject, RULE_CANCELLED } from '../../../../core/combat/rule-warning';
import type { MasterWarning } from '../../../../shared/rule-warning/master-warning';

export { RULE_CANCELLED };

/** The options changed between the tap and the roll. */
export const AIM_CHANGED =
  'O ataque ou o alvo mudou enquanto você confirmava. Confira e confirme de novo.';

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
  readonly keys: ActionKey;
  /** The damage figure the master chose; unset for an attack that has none to choose. */
  readonly figure?: DamageFigureKind;
  /** The typed d20 of the target's duplicates (Reflexos); 0 without one. */
  readonly duplicateFace: number;
}

/** The NPC's attack roll, with the master's warning: `RULE_CANCELLED` when the master reads it and gives up. */
export function sendNpcAttack(warning: MasterWarning, api: CombatClient, a: NpcAttack) {
  // Everything the request carries: another of any is another request.
  const key = a.keys.keyFor({
    attacker: a.attackerId,
    attack: a.attack.key,
    target: a.target,
    die: a.die,
    mode: a.mode,
    distance: a.distance?.value,
    figure: a.figure,
    duplicateFace: a.duplicateFace,
  });
  return warning.send(
    () =>
      combatSubject(a.encounter, a.attackerId, a.attack.name, {
        targets: a.targets,
        beyondFt: () => a.distance?.beyondFt,
      }),
    key,
    (confirmedRules, sendKey) => {
      const base = [
        a.campaignId,
        a.encounter.id,
        a.attackerId,
        a.attack.key,
        a.target,
        a.die,
        sendKey,
        false,
        '',
        a.mode,
      ] as const;
      const extras = {
        ...(a.distance ? { distance: a.distance.value } : {}),
        ...(a.figure === undefined ? {} : { figure: a.figure }),
        ...(confirmedRules ? { confirmedRules } : {}),
        ...(a.duplicateFace ? { duplicateD20Face: a.duplicateFace } : {}),
      };
      return Object.keys(extras).length > 0
        ? api.attacks.rollAttack(...base, '', extras)
        : api.attacks.rollAttack(...base);
    },
  );
}
