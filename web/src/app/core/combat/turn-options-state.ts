import { computed, signal } from '@angular/core';

import type { Encounter, GetTurnOptionsResponse } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';
import { askAgain, RetryLater } from './retry-later';

/** The turn the options are asked in: the round and who is on turn (in a joint turn, the group). */
export function turnOf(
  e: Pick<Encounter, 'round' | 'currentCombatantId' | 'turnGroupIds'>,
): string {
  const who = e.turnGroupIds.length > 1 ? [...e.turnGroupIds].sort().join() : e.currentCombatantId;
  return `${e.round}:${who}`;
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
export class TurnOptionsState {
  readonly data = signal<GetTurnOptionsResponse | null>(null);
  /** The number of the last question asked, and of the answer on screen. */
  private readonly asked = signal(0);
  private readonly shown = signal(0);
  /**
   * A newer question is out than the answer on screen, or it failed and waits to be asked
   * again: the options may still be the ones from before the last change of the combat (an
   * action just spent). "Encerrar turno" waits for them before it decides whether to ask.
   */
  readonly settling = computed(() => this.asked() > this.shown());
  /**
   * The first options of whoever is asked about are on the way: nothing is on screen for them yet. What the answer moves waits
   * for it. A new read of the same options in the same turn never brings it back, and an answer that failed does not end it.
   */
  readonly awaiting = computed(() => this.data() === null && this.settling());
  private readonly refused = signal(false);
  /** The read was refused and there is nothing of this turn on screen: the page says that it could not read them. */
  readonly unread = computed(() => this.refused() && this.data() === null);
  /** The combat revision the answer on screen was asked at. */
  readonly revision = signal(0);
  private subject = '';
  private fight = '';
  private turn = '';
  private readonly later = new RetryLater();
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
    this.later.stop();
    const mine = this.asked() + 1;
    this.asked.set(mine);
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
      this.later.reset();
    }
    try {
      const res = await api.moves.turnOptions(campaignId, encounterId, combatantId);
      if (mine > this.shown()) {
        this.shown.set(mine);
        this.data.set(res);
        this.revision.set(revision);
        this.carried.set(null);
        if (mine === this.asked()) {
          this.later.reset();
        }
      }
    } catch (err) {
      // A newer question out answers for this one.
      if (mine !== this.asked()) {
        return;
      }
      if (askAgain(err)) {
        this.later.after(
          () => void this.load(api, campaignId, encounterId, combatantId, revision, turn),
        );
        return;
      }
      this.shown.set(mine);
      this.later.reset();
      this.refused.set(true);
      this.carried.set(null);
    }
  }

  /** The live connection is back: what failed is asked again at once. */
  retry(): void {
    this.later.now();
  }

  clear(): void {
    const mine = this.asked() + 1;
    this.asked.set(mine);
    this.shown.set(mine);
    this.subject = '';
    this.fight = '';
    this.turn = '';
    this.refused.set(false);
    this.later.reset();
    this.data.set(null);
    this.carried.set(null);
  }
}
