// Who the master's area cast marks: everyone placed, and the NPCs and creatures among them.
import { computed } from '@angular/core';
import { create } from '@bufbuild/protobuf';

import { TargetInReachSchema } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatState } from '../../../../core/combat/combat-state';
import { isPlayer } from '../../../../core/combat/combat-view';
import { isCreature } from '../../../../core/combat/creature-names';

export function areaCombatants(state: CombatState, casterId: string) {
  const combatants = computed(() => state.encounter()?.combatants ?? []);
  return {
    combatants,
    /** Everyone placed on the map, hidden ones too: "Centrar em…" for the master. */
    seen: computed(() =>
      combatants()
        .filter((c) => c.placed && c.id !== casterId)
        .map((c) => create(TargetInReachSchema, { combatantId: c.id, label: c.label })),
    ),
    npcs: computed(
      () =>
        new Set(
          combatants()
            .filter((c) => !isPlayer(c) && !isCreature(c))
            .map((c) => c.id),
        ),
    ),
    creatures: computed(
      () =>
        new Set(
          combatants()
            .filter(isCreature)
            .map((c) => c.id),
        ),
    ),
  };
}
