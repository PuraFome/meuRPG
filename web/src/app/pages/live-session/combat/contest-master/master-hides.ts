import { Injectable, signal } from '@angular/core';

import type { ContestState } from '../../../../core/combat/contest-state';

/** The master's contest facts (`ContestMaster` reads them): the NPC card's lines about a Hide, and who is surprised on the order and the turn panel. */
@Injectable({ providedIn: 'root' })
export class MasterHides {
  readonly current = signal<ContestState | null>(null);

  /** The master reads every combatant; a player's page has no `ContestMaster`, so this is never true there. */
  isSurprised(combatantId: string): boolean {
    return this.current()?.surprised().includes(combatantId) ?? false;
  }
}
