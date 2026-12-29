import { Injectable, type WritableSignal, computed, signal } from '@angular/core';

import type { NpcCheckRead } from '../../../gen/meurpg/play/v1/scene_pb';
import { ActionKey, newKey } from '../connect/idempotency';
import { type NpcCardVm, cardOf } from './npc-check-card';
import { skipErrorText } from './npc-check-errors';

/** What the master's card needs from the server. */
export interface NpcCheckApi {
  /** The latest check of the open session, `null` when it has had none or is not open. */
  latest(campaignId: string): Promise<NpcCheckRead | null>;
  skip(campaignId: string, holdId: string, key: string): Promise<NpcCheckRead>;
}

/**
 * The master's card of the NPC check: the check the server holds or settled last (`GetNpcCheck`, read again on every hint that
 * the held rolls changed and after a reload), "Continuar sem esperar", and the "X" that hides a settled card on this device
 * only, in memory (nothing is stored in the browser) until the page reloads. A hidden card comes back when the next check is rolled. A skip that failed reads the card again.
 */
export class NpcCheckState {
  private readonly current = signal<NpcCheckRead | null>(null);
  private reads = 0;
  private readonly keys: ActionKey;
  private readonly failure = signal('');
  /** Why the last skip did not get through; nothing once the check reads as settled, which the card itself then says. */
  readonly error = computed(() => (this.card()?.settled ? '' : this.failure()));
  readonly busy = signal(false);

  /** The card to draw: the check as the server last said it, unless the master hid it. */
  readonly card = computed<NpcCardVm | null>(() => {
    const read = this.current();
    const card = read ? cardOf(read) : null;
    return card && card.key === this.hidden() && card.settled ? null : card;
  });

  constructor(
    private readonly api: NpcCheckApi,
    make: () => string = newKey,
    /** The key of the card the master hid. The page keeps it beyond this object (see `NpcCheckHidden`), so a scene opening or closing does not bring the card back. */
    private readonly hidden: WritableSignal<string> = signal(''),
  ) {
    this.keys = new ActionKey(make);
  }

  /** Reads the latest check. A read that a newer one overtook is dropped, and a failed one keeps what the card shows. */
  async load(campaignId: string): Promise<void> {
    const mine = ++this.reads;
    try {
      const read = await this.api.latest(campaignId);
      if (mine === this.reads) {
        this.current.set(read);
      }
    } catch {
      // The next hint reads again; the card stays as it was.
    }
  }

  /** A check the master just rolled: it is the new card, and an "X" of an older one never hides it. */
  apply(read: NpcCheckRead): void {
    this.reads++;
    this.failure.set('');
    this.hidden.set('');
    this.current.set(read);
  }

  /** The "X" of a settled card. */
  dismiss(): void {
    const card = this.card();
    if (card?.settled) {
      this.hidden.set(card.key);
    }
  }

  /** "Continuar sem esperar": closes every question that still waits; the answer is the settled check. */
  async skip(campaignId: string): Promise<void> {
    const hold = this.current()?.holdId;
    if (!hold || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.failure.set('');
    try {
      const read = await this.api.skip(campaignId, hold, this.keys.keyFor({ skip: hold }));
      this.keys.renew();
      this.reads++;
      this.current.set(read);
    } catch (err) {
      await this.load(campaignId);
      this.failure.set(skipErrorText(err));
    } finally {
      this.busy.set(false);
    }
  }
}

/** The key of the settled card the master hid with the "X", kept for the page (root-provided) so that the master's board, recreated by a scene opening or closing, does not draw it again. A reload clears it. */
@Injectable({ providedIn: 'root' })
export class NpcCheckHidden {
  readonly key = signal('');
}
