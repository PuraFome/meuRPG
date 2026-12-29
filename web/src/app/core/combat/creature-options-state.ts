import { signal } from '@angular/core';

import type { GetTurnOptionsResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';
import { askAgain, OptionsReads } from './options-reads';

/** What one round of reads leaves: the answers (a failed or skipped read keeps what there was), and which were lost or refused. */
function readOf(
  ids: readonly string[],
  asking: readonly string[],
  results: readonly PromiseSettledResult<GetTurnOptionsResponse>[],
  before: ReadonlyMap<string, GetTurnOptionsResponse>,
) {
  const data = new Map<string, GetTurnOptionsResponse>();
  const refused: string[] = [];
  let lost = false;
  for (const id of ids) {
    const r = results[asking.indexOf(id)];
    if (r?.status === 'rejected') {
      if (askAgain(r.reason)) {
        lost = true;
      } else {
        refused.push(id);
      }
    }
    const value = r?.status === 'fulfilled' ? r.value : before.get(id);
    if (value) {
      data.set(id, value);
    }
  }
  return { data, lost, refused };
}

/**
 * The turn options of each creature the player plays (`GetTurnOptions` on a creature: its attacks with their
 * numbers, its standard actions, its movement; the owner's player and the master only). The rule of
 * `TurnOptionsState`, for several at a time: the page asks again whenever the combat changes, a slow answer that
 * arrives after a newer question was sent is dropped, options of another turn are never shown, and a failed read
 * keeps what this turn had and is asked again, the state settling meanwhile. A refused creature (`askAgain`) keeps
 * what this turn had, is not asked again until the combat changes and holds nobody.
 */
export class CreatureOptionsState extends OptionsReads {
  readonly data = signal<ReadonlyMap<string, GetTurnOptionsResponse>>(new Map());
  /** The creatures whose read was refused with nothing of this turn on screen. */
  readonly unread = signal<ReadonlySet<string>>(new Set());

  async load(
    api: CombatClient,
    campaignId: string,
    encounterId: string,
    ids: readonly string[],
    revision = 0,
    turn = '',
    refused: ReadonlySet<string> = new Set(),
  ): Promise<void> {
    const mine = this.ask();
    if (this.turn !== turn) {
      this.turn = turn;
      this.data.set(new Map());
      this.waits = 0;
    }
    this.unread.set(new Set([...this.unread()].filter((id) => refused.has(id))));
    const asking = ids.filter((id) => !refused.has(id));
    const results = await Promise.allSettled(
      asking.map((id) => api.moves.turnOptions(campaignId, encounterId, id)),
    );
    if (!this.latest(mine)) {
      return;
    }
    const read = readOf(ids, asking, results, this.data());
    const skip = new Set([...refused, ...read.refused]);
    this.data.set(read.data);
    this.unread.set(new Set([...skip].filter((id) => !read.data.has(id))));
    this.revision.set(revision);
    if (read.lost) {
      this.askLater(() => void this.load(api, campaignId, encounterId, ids, revision, turn, skip));
      return;
    }
    this.settle(mine);
  }

  override clear(): void {
    super.clear();
    this.data.set(new Map());
    this.unread.set(new Set());
  }
}
