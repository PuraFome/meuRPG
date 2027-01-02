import { linkedSignal, signal } from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';

import { type Encounter, EncounterBlockedReason } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';
import { combatErrorMessage, encounterBlocked } from './combat-errors';
import type { CombatState } from './combat-state';
import { RULE_CANCELLED, type RuleCancelled } from './rule-warning';
import { turnOf } from './turn-options-state';

/** What `CombatCalls` reads from the screen it serves. */
export interface CombatCallsContext {
  readonly api: Pick<CombatClient, 'turn'>;
  readonly campaignId: () => string;
  /** The combat as the screen shows it, or `null` before it is read. */
  readonly encounter: () => Encounter | null;
  readonly state: () => CombatState;
}

/** The codes after which what the screen shows may be stale, so the combat is read again. */
export const STALE_CODES: ReadonlySet<Code> = new Set([
  Code.Aborted,
  Code.FailedPrecondition,
  Code.NotFound,
  Code.Unavailable,
  Code.DeadlineExceeded,
]);

/** The refusal on screen, and what makes it one of the past. */
interface Said {
  readonly text: string;
  /** The turn the page shows once the refusal's own read of the combat is over; `null` until then. */
  turn: string | null;
  /** About a damage that waits. */
  readonly damage: boolean;
}

/** The fight, whether it runs, and whose turn it is. */
const turnKeyOf = (e: Encounter | null) => (e ? `${e.id}:${e.status}:${turnOf(e)}` : '');

/**
 * The calls of the combat screen that answer with the combat: one at a time (`busy`), the answer applied at once, a refusal
 * said in Portuguese (`error`), and the combat read again when the refusal means the screen is stale. The screen and the
 * parts it is made of (moving, the sheets) share this state, so a tap in one part waits for a call in another.
 */
export class CombatCalls {
  readonly busy = signal(false);
  readonly error = signal('');
  /** Whose end of a part the refusal is, for its button to say it instead of the top; `''` for any other. Each change of `error` empties it. */
  readonly endOf = linkedSignal({ source: this.error, computation: () => '' });

  private said: Said | null = null;
  /** The calls that had answered when the refusal was said. */
  private answers = 0;
  /** The page showed a damage that waits: without one, its refusal is all that says it. */
  private damageShown = false;
  /** Bumped once a refusal has its turn, for `follow` to look again. */
  private readonly dated = signal(0);

  constructor(private readonly ctx: CombatCallsContext) {}

  /**
   * Takes the refusal off the page when it is of the past: another call answered, the turn passed (or the fight ended,
   * or is another), or the damage the page showed no longer waits, whoever applied it. To be called in an effect.
   * The text that went (`''` with none), or `null` when nothing changed. `damageWaits` is `null` while the page cannot tell.
   */
  follow(damageWaits: boolean | null = null, reasonStands = false): string | null {
    this.dated();
    const answers = this.ctx.state().answers();
    const turn = turnKeyOf(this.ctx.encounter());
    const said = this.said;
    let over = this.isPast(answers, reasonStands);
    this.answers = answers;
    if (said && said.turn !== null) {
      over ||= said.turn !== turn || (said.damage && this.damageShown && damageWaits === false);
    }
    // Not while the refusal's own read is out: that read may already show the damage applied.
    if (!said || said.turn !== null) {
      this.damageShown = damageWaits ?? this.damageShown;
    }
    if (!over) {
      return null;
    }
    this.said = null;
    this.error.set('');
    return said?.text ?? '';
  }

  /** Another call answered, or the end button on screen says why the refused turn cannot end. */
  private isPast(answers: number, reasonStands: boolean): boolean {
    return answers !== this.answers || (reasonStands && !!this.endOf());
  }

  /** Runs a call that answers with the combat: applies it, or says why not. A refusal that means the screen is stale reads the
   * combat again. `false` when it was not made (no combat, another call in the air, or the master's "Cancelar") or failed.
   * `words` gives a call its own sentence for a refusal; `''` leaves the usual one. `ends` names the end of a part the call asks for. */
  async run(
    call: (e: Encounter) => Promise<Encounter | RuleCancelled>,
    words?: (err: unknown) => string,
    ends = '',
  ): Promise<boolean> {
    const e = this.ctx.encounter();
    if (!e || this.busy()) {
      return false;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const answer = await call(e);
      if (answer === RULE_CANCELLED) {
        return false;
      }
      this.ctx.state().apply(answer);
      return true;
    } catch (err) {
      await this.say(words?.(err) || combatErrorMessage(err), err, ends);
      return false;
    } finally {
      this.busy.set(false);
    }
  }

  /** Says every sentence of `error`, and reads the combat again if `err` means the screen is stale: its turn is the one
   * shown after that read. An empty text says nothing. */
  async say(text: string, err?: unknown, ends = ''): Promise<void> {
    const reason = err ? encounterBlocked(err)?.reason : undefined;
    const damage = reason === EncounterBlockedReason.PENDING_DAMAGE;
    const said: Said | null = text ? { text, turn: null, damage } : null;
    if (said) {
      this.said = said;
      this.answers = this.ctx.state().answers();
      this.error.set(text);
      // A save against death takes the end button away.
      this.endOf.set(reason === EncounterBlockedReason.DEATH_SAVE_DUE ? '' : ends);
    }
    if (err !== undefined) {
      await this.refreshAfter(err);
    }
    if (said) {
      said.turn = turnKeyOf(this.ctx.encounter());
      this.dated.update((n) => n + 1);
    }
  }

  /** Runs a call whose refusal the caller says where it was asked: applies the answer, or reads the combat again when stale and
   * throws. Neither `busy` nor `error` moves. Nothing is made without a combat. */
  async answered(call: (e: Encounter) => Promise<Encounter>): Promise<void> {
    const e = this.ctx.encounter();
    if (!e) {
      return;
    }
    try {
      this.ctx.state().apply(await call(e));
    } catch (err) {
      await this.refreshAfter(err);
      throw err;
    }
  }

  /** Reads the combat again after a failure that may mean the screen is stale; a failed read is left to the stream's next `ready`. */
  async refreshAfter(err: unknown): Promise<void> {
    if (!STALE_CODES.has(ConnectError.from(err).code)) {
      return;
    }
    const state = this.ctx.state();
    const ticket = state.beginRead();
    try {
      state.applyRead(ticket, await this.ctx.api.turn.get(this.ctx.campaignId()));
    } catch {
      // The stream's next `ready` reads it again.
    }
  }
}
