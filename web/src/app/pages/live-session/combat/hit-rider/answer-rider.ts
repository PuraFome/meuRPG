import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatTurnCalls } from '../../../../core/combat/combat-client-turn';
import { combatSubject, type RuleCancelled } from '../../../../core/combat/rule-warning';
import type { MasterWarning } from '../../../../shared/rule-warning/master-warning';
import type { RiderPick } from './hit-rider-card';

/** `UseHitRider`; "Aplicar" of a creature's grapple past a rule asks the master first (#1476). */
export function answerRiderWarned(
  warning: MasterWarning,
  turn: Pick<CombatTurnCalls, 'useHitRider'>,
  campaignId: string,
  encounter: Encounter,
  pick: RiderPick,
): Promise<Encounter | RuleCancelled> {
  const call = [campaignId, encounter.id, pick.id, pick.choice] as const;
  return warning.send(
    () => {
      const offer = encounter.hitRiders.find((o) => o.id === pick.id);
      const what = offer?.actionNamePt || 'Efeito do ataque';
      return combatSubject(encounter, offer?.attackerId ?? '', what);
    },
    '',
    (rules) => (rules ? turn.useHitRider(...call, undefined, rules) : turn.useHitRider(...call)),
  );
}
