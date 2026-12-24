import { Injectable, signal } from '@angular/core';

import type { ContestState } from '../../../../core/combat/contest-state';

/** The master's contest facts (`ContestMaster` reads them), for the NPC card's lines about a Hide. */
@Injectable({ providedIn: 'root' })
export class MasterHides {
  readonly current = signal<ContestState | null>(null);
}
