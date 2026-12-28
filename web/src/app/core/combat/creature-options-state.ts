import { computed, signal } from '@angular/core';

import type { GetTurnOptionsResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';
import { answerLost } from '../connect/idempotency';
import { RetryLater } from './retry-later';

/** What one round of reads leaves: the answers (a lost one keeps what there was), and which were lost or refused. */
function readOf(
  ids: readonly string[],
  results: readonly PromiseSettledResult<GetTurnOptionsResponse>[],
  before: ReadonlyMap<string, GetTurnOptionsResponse>,
) {
  const data = new Map<string, GetTurnOptionsResponse>();
  const refused: string[] = [];
  let lost = false;
  results.forEach((r, i) => {
    let value = r.status === 'fulfilled' ? r.value : undefined;
    if (r.status === 'rejected') {
      if (answerLost(r.reason)) {
        lost = true;
        value = before.get(ids[i]);
      } else {
        refused.push(ids[i]);
      }
    }
    if (value) {
      data.set(ids[i], value);
    }
  });
  return { data, lost, refused };
}

/**
 * The turn options of each creature the player plays (`GetTurnOptions` on a creature: its attacks with their
 * numbers, its standard actions, its movement; the owner's player and the master only). The rule of
 * `TurnOptionsState`, for several at a time: the page asks again whenever the combat changes, a slow answer that
 * arrives after a newer question was sent is dropped, options of another turn are never shown, and a read whose answer
 * was lost keeps what this turn had and is asked again, the state settling meanwhile. A refused creature has no data
 * and holds nobody.
 */
export class CreatureOptionsState {
  readonly data = signal<ReadonlyMap<string, GetTurnOptionsResponse>>(new Map());
  /** The combat revision the answers on screen were asked at. */
  readonly revision = signal(0);
  private readonly asked = signal(0);
  private readonly shown = signal(0);
  /** A read is out, or its answer was lost and waits to be asked again: what is on screen may be old or missing. */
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
    refused: ReadonlySet<string> = new Set(),
  ): Promise<void> {
    this.later.stop();
    const mine = this.asked() + 1;
    this.asked.set(mine);
    if (this.turn !== turn) {
      this.turn = turn;
      this.data.set(new Map());
      this.later.reset();
    }
    const asking = ids.filter((id) => !refused.has(id));
    const results = await Promise.allSettled(
      asking.map((id) => api.moves.turnOptions(campaignId, encounterId, id)),
    );
    if (mine !== this.asked()) {
      return;
    }
    const read = readOf(asking, results, this.data());
    this.data.set(read.data);
    this.revision.set(revision);
    if (read.lost) {
      const skip = new Set([...refused, ...read.refused]);
      this.later.after(
        () => void this.load(api, campaignId, encounterId, ids, revision, turn, skip),
      );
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
