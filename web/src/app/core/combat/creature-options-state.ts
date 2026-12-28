import { computed, signal } from '@angular/core';

import type { GetTurnOptionsResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';
import { RetryLater } from './retry-later';

/**
 * The turn options of each creature the player plays (`GetTurnOptions` on a creature: its attacks with their
 * numbers, its standard actions, its movement; the owner's player and the master only). The rule of
 * `TurnOptionsState`, for several at a time: the page asks again whenever the combat changes, a slow answer that
 * arrives after a newer question was sent is dropped, options of another turn are never shown, and a failed read
 * keeps what this turn had and is asked again, the state settling meanwhile.
 */
export class CreatureOptionsState {
  readonly data = signal<ReadonlyMap<string, GetTurnOptionsResponse>>(new Map());
  /** The combat revision the answers on screen were asked at. */
  readonly revision = signal(0);
  private readonly asked = signal(0);
  private readonly shown = signal(0);
  /** A read is out, or failed and waits to be asked again: what is on screen may be old or missing. */
  readonly settling = computed(() => this.asked() > this.shown());
  private turn = '';
  private readonly later = new RetryLater();

  async load(
    api: CombatClient,
    campaignId: string,
    encounterId: string,
    ids: readonly string[],
    revision = 0,
    turn = '',
  ): Promise<void> {
    this.later.stop();
    const mine = this.asked() + 1;
    this.asked.set(mine);
    if (this.turn !== turn) {
      this.turn = turn;
      this.data.set(new Map());
      this.later.reset();
    }
    const results = await Promise.allSettled(
      ids.map((id) => api.moves.turnOptions(campaignId, encounterId, id)),
    );
    if (mine !== this.asked()) {
      return;
    }
    const before = this.data();
    const next = new Map<string, GetTurnOptionsResponse>();
    results.forEach((r, i) => {
      const value = r.status === 'fulfilled' ? r.value : before.get(ids[i]);
      if (value) {
        next.set(ids[i], value);
      }
    });
    this.data.set(next);
    this.revision.set(revision);
    if (results.some((r) => r.status === 'rejected')) {
      this.later.after(() => void this.load(api, campaignId, encounterId, ids, revision, turn));
      return;
    }
    this.shown.set(mine);
    this.later.reset();
  }

  /** The live connection is back: what failed is asked again at once. */
  retry(): void {
    this.later.now();
  }

  clear(): void {
    const mine = this.asked() + 1;
    this.asked.set(mine);
    this.shown.set(mine);
    this.turn = '';
    this.later.reset();
    this.data.set(new Map());
  }
}
