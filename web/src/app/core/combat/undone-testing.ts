import { signal } from '@angular/core';
import { create } from '@bufbuild/protobuf';

import {
  type CombatLogEntry,
  CombatLogEntrySchema,
  CombatLogKind,
  type CombatLogRound,
  PendingDamageStatus,
} from '../../../gen/meurpg/play/v1/combat_pb';
import type { UndoneLog } from './undone-watch';

/** An entry of the log for specs: an attack of `t` on `g`, unless `over` says otherwise. */
export function logEntry(id: string, over: object = {}): CombatLogEntry {
  return create(CombatLogEntrySchema, {
    id,
    kind: CombatLogKind.ATTACK,
    actorId: 't',
    targetId: 'g',
    key: 'attack:longsword',
    ...over,
  });
}

export function damageIn(status: keyof typeof PendingDamageStatus): object {
  return { status: PendingDamageStatus[status] };
}

/** The page's log, told by the spec: `tell` is a read of the whole log. */
export function fakeLog() {
  const rounds = signal<readonly CombatLogRound[]>([]);
  const loaded = signal(false);
  const log: UndoneLog = { rounds, loaded, holds: () => true };
  const tell = (...entries: CombatLogEntry[]) => {
    rounds.set([{ round: 2, entries } as unknown as CombatLogRound]);
    loaded.set(true);
  };
  return { log, tell, loaded, rounds };
}
