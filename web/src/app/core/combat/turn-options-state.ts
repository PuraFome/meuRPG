import { computed, signal } from '@angular/core';

import type { Encounter, GetTurnOptionsResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';
import { askAgain, OptionsReads } from './options-reads';

/**
 * The turn the options are asked in: the round and who is on turn (in a joint turn, the group). Inside a round nobody takes
 * two turns, so it is still the turn of `previous` while a member of that one is on turn: one that falls, or comes back by an
 * undo, starts no other turn. Whoever keeps a key passes it.
 */
export function turnOf(
  e: Pick<Encounter, 'round' | 'currentCombatantId' | 'turnGroupIds'>,
  previous = '',
): string {
  const ids = e.turnGroupIds.length > 0 ? e.turnGroupIds : [e.currentCombatantId].filter(Boolean);
  const [round, before = ''] = previous.split(':');
  const held = before.split(',');
  if (round === `${e.round}` && ids.some((id) => held.includes(id))) {
    return previous;
  }
  return `${e.round}:${[...ids].sort().join()}`;
}

/** What the last answer listed of the fight's damages, and whom it was asked for. */
export type CarriedDamages = Pick<GetTurnOptionsResponse, 'pendingDamages'> & {
  readonly subjectId: string;
};

/**
 * The options of one combatant on this screen (`GetTurnOptions`): the
 * player's own, or the master's current one. The page asks again whenever
 * the combat changes. Options asked for in another turn are never shown: the
 * page is loading until this turn's come. A failed read is asked again, and the
 * page stays loading meanwhile; a refusal the same question cannot change
 * (`askAgain`) ends the loading and keeps what this turn had. An answer is shown when it is newer than the one on
 * screen, even if a newer question is already out: the screen never goes
 * back to an older economy, and never keeps an older one while a fresher
 * answer is in hand (dropping it kept the economy from before the last
 * action on screen until the next answer came).
 */
export class TurnOptionsState extends OptionsReads {
  readonly data = signal<GetTurnOptionsResponse | null>(null);
  /**
   * The first options of whoever is asked about are on the way: nothing is on screen for them yet. What the answer moves waits
   * for it. A new read of the same options in the same turn never brings it back, and an answer that failed does not end it.
   */
  readonly awaiting = computed(() => this.data() === null && this.settling());
  private readonly refused = signal(false);
  /** The read was refused and there is nothing of this turn on screen: the page says that it could not read them. */
  readonly unread = computed(() => this.refused() && this.data() === null);
  private subject = '';
  private fight = '';
  /**
   * While the answer for another combatant of the same fight is on the way: the damages of the
   * last one, which the master's page keeps on screen (`data` itself is never carried over).
   */
  readonly carried = signal<CarriedDamages | null>(null);

  async load(
    api: CombatClient,
    campaignId: string,
    encounterId: string,
    combatantId: string,
    revision = 0,
    turn = '',
  ): Promise<void> {
    const mine = this.ask();
    this.refused.set(false);
    // Another combatant's economy is never shown for this one while the answer comes, and no
    // answer asked for before belongs to this one.
    const fight = `${campaignId}/${encounterId}`;
    if (this.fight !== fight) {
      this.fight = fight;
      this.subject = '';
      this.data.set(null);
      this.carried.set(null);
    }
    if (this.subject !== combatantId || this.turn !== turn) {
      const last = this.data();
      if (last) {
        this.carried.set({ pendingDamages: last.pendingDamages, subjectId: this.subject });
      }
      this.subject = combatantId;
      this.turn = turn;
      this.data.set(null);
      this.shown.set(mine - 1);
      this.waits = 0;
    }
    try {
      const res = await api.moves.turnOptions(campaignId, encounterId, combatantId);
      if (mine > this.shown()) {
        this.settle(mine);
        this.data.set(res);
        this.revision.set(revision);
        this.carried.set(null);
      }
    } catch (err) {
      // A newer question out answers for this one.
      if (!this.latest(mine)) {
        return;
      }
      if (askAgain(err)) {
        this.askLater(
          () => void this.load(api, campaignId, encounterId, combatantId, revision, turn),
        );
        return;
      }
      this.settle(mine);
      this.refused.set(true);
      this.carried.set(null);
    }
  }

  override clear(): void {
    super.clear();
    this.subject = '';
    this.fight = '';
    this.refused.set(false);
    this.data.set(null);
    this.carried.set(null);
  }
}
