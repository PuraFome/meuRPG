import { TestBed } from '@angular/core/testing';
import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  GetTurnOptionsResponseSchema,
  type PendingDamage,
  PendingDamageSchema,
  PendingDamageStatus,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import { TurnPanel } from './turn-panel';

/** The turn panel on the player's own turn while their wolf owes a damage, and what "Rolar o dano" emitted. */
export function wolfTurn() {
  const fixture = TestBed.createComponent(TurnPanel);
  const members = [
    combatant({ id: 'pen', label: 'Pensantus', kind: CombatantKind.PLAYER, mine: true }),
    combatant({ id: 'w', label: 'Lobo 1', kind: CombatantKind.CREATURE, controlledByMe: true }),
    combatant({ id: 'g', label: 'Goblin' }),
  ];
  fixture.componentRef.setInput(
    'encounter',
    encounter({ combatants: members, currentCombatantId: 'pen' }),
  );
  const bite = create(PendingDamageSchema, {
    id: 'c',
    attackerId: 'w',
    targetId: 'g',
    actionNamePt: 'Mordida',
    status: PendingDamageStatus.AWAITING_ROLL,
  });
  fixture.componentRef.setInput(
    'creatureOptions',
    new Map([['w', create(GetTurnOptionsResponseSchema, { pendingDamages: [bite] })]]),
  );
  const rolled: PendingDamage[] = [];
  fixture.componentInstance.rollOwed.subscribe((p) => rolled.push(p));
  fixture.detectChanges();
  return { el: fixture.nativeElement as HTMLElement, emitted: () => rolled };
}
