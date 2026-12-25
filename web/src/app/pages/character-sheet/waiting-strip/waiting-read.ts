import { inject, signal } from '@angular/core';

import type { Encounter } from '../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../core/combat/combat-client';
import { type WaitingQuestion, waitingQuestion } from '../../../core/combat/waiting-question';

/**
 * Reads the fight for the question that waits: one read at a time, so a burst of events causes one more read and not one
 * each. A failed read keeps what is shown; `clear` empties it and drops the answer of a read still in flight.
 */
export class WaitingRead {
  private readonly shown = signal<WaitingQuestion | null>(null);
  readonly question = this.shown.asReadonly();
  private reading = false;
  private again = false;
  private generation = 0;

  constructor(private readonly read: (campaignId: string) => Promise<Encounter | null>) {}

  /** What the stream of the session is handed for the combat; nothing for the master, who is never told. */
  follower(campaignId: string, master: boolean): ((over: boolean) => void) | undefined {
    return master ? undefined : (over) => (over ? this.clear() : this.refresh(campaignId));
  }

  refresh(campaignId: string): void {
    if (this.reading) {
      this.again = true;
      return;
    }
    this.reading = true;
    void this.run(campaignId, this.generation);
  }

  clear(): void {
    this.generation++;
    this.reading = false;
    this.again = false;
    this.shown.set(null);
  }

  private async run(campaignId: string, generation: number): Promise<void> {
    do {
      this.again = false;
      try {
        const encounter = await this.read(campaignId);
        if (generation === this.generation) {
          this.shown.set(waitingQuestion(encounter));
        }
      } catch {
        // The next event or reconnection reads again.
      }
    } while (generation === this.generation && this.again);
    if (generation === this.generation) {
      this.reading = false;
    }
  }
}

/** The reader of a page: the fight as `CombatClient` reads it. */
export function injectWaitingRead(): WaitingRead {
  const combat = inject(CombatClient);
  return new WaitingRead((campaignId) => combat.turn.get(campaignId));
}
