import { signal, untracked } from '@angular/core';

import {
  CombatLogKind,
  type CombatLogEntry,
  type Encounter,
  EncounterBlockedReason,
  EncounterStatus,
  HitRiderChoice,
  HitRiderKind,
  type HitRiderOffer,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatCalls } from '../../../../core/combat/combat-calls';
import type { CombatClient } from '../../../../core/combat/combat-client';
import { combatErrorMessage, encounterBlocked } from '../../../../core/combat/combat-errors';
import { hitRiderText } from '../../../../core/combat/combat-log-actions';
import type { CombatState } from '../../../../core/combat/combat-state';
import { riderNote } from '../../../../core/combat/feature-rider-text';

/** One offer answered on the card: PUSH, PULL or DECLINE, and how far when a distance was chosen. */
export interface FeaturePick {
  readonly offer: HitRiderOffer;
  readonly choice: HitRiderChoice;
  readonly distanceFt?: number;
}

/** An offer that left without this page's answer, until "Entendi". */
export interface GoneRider {
  readonly id: string;
  readonly text: string;
}

export interface FeatureRiderContext {
  readonly api: Pick<CombatClient, 'turn'>;
  readonly calls: CombatCalls;
  readonly campaignId: () => string;
  readonly encounter: () => Encounter | null;
  readonly state: () => CombatState;
  /** The note of the turn (`groups__note`). */
  readonly note: (text: string) => void;
}

/** An offer as first seen on this page. */
interface Seen {
  readonly offer: HitRiderOffer;
  readonly encounterId: string;
  readonly turnKey: string;
  readonly target: string;
  /** The log lines that were already there: none of them is its answer. */
  readonly known: Promise<readonly string[]>;
}

const features = (e: Encounter) =>
  (e.hitRiders ?? []).filter((o) => o.kind === HitRiderKind.FEATURE);

const sameRider = (a: HitRiderOffer, b: HitRiderOffer) =>
  a.attackerId === b.attackerId && a.actionKey === b.actionKey;

/**
 * The offers of a push or a pull over the page's life: their answers, sent one after another, and the ones that left the
 * combat without an answer of this page. A page that opens later has seen none of them.
 */
export class FeatureRiderFlow {
  /** The hit whose answer is on its way (`hit_id`). */
  readonly sending = signal('');
  /** Why an answer was refused, by hit. */
  readonly errors = signal<ReadonlyMap<string, string>>(new Map());
  readonly gone = signal<readonly GoneRider[]>([]);
  /** Offers the server said no longer count while the combat could not be read again: not drawn. */
  readonly over = signal<ReadonlySet<string>>(new Set());

  private readonly seen = new Map<string, Seen>();
  private readonly answered = new Set<string>();
  /** The log lines already taken as the answer of an offer. */
  private readonly claimed = new Set<string>();
  private encounterId = '';

  constructor(private readonly ctx: FeatureRiderContext) {}

  dismiss(id: string): void {
    this.gone.update((all) => all.filter((g) => g.id !== id));
  }

  /** To be called in an effect, with the combat and the key of the turn. Waits while an answer is on its way. */
  observe(e: Encounter | null, turnKey: string): void {
    if (!this.sending()) {
      untracked(() => this.read(e, turnKey));
    }
  }

  private read(e: Encounter | null, turnKey: string): void {
    const active = e?.status === EncounterStatus.ACTIVE ? e : null;
    if (!active || active.id !== this.encounterId) {
      this.seen.clear();
      this.gone.set([]);
      this.encounterId = active?.id ?? '';
    }
    if (!active) {
      return;
    }
    const open = features(active);
    for (const o of open) {
      if (!this.seen.has(o.id)) {
        this.seen.set(o.id, {
          offer: o,
          encounterId: active.id,
          turnKey,
          target: active.combatants.find((c) => c.id === o.targetId)?.label ?? 'alguém',
          known: this.lines(active.id, o).then((all) => all.map((l) => l.id)),
        });
      }
    }
    const left = [...this.seen.values()].filter((s) => !open.some((o) => o.id === s.offer.id));
    for (const s of left) {
      this.seen.delete(s.offer.id);
    }
    const unanswered = left.filter((s) => !this.answered.has(s.offer.id));
    if (unanswered.length > 0) {
      void this.tell(unanswered, turnKey);
    }
  }

  /** What became of the offers that left: the log's sentence when somebody else answered, else the notice. */
  private async tell(left: readonly Seen[], turnKey: string): Promise<void> {
    const found: { seen: Seen; line: CombatLogEntry | undefined }[] = [];
    for (const seen of left) {
      found.push({ seen, line: await this.answerLine(seen) });
    }
    for (const { seen, line } of found) {
      if (line) {
        this.ctx.note(`${line.actorLabel}${hitRiderText(line)}.`);
      } else if (
        // Closed by the answer to another offer of the same once-a-turn rider.
        !found.some(
          (f) =>
            f.line &&
            f.line.hitRider?.choice !== HitRiderChoice.DECLINE &&
            sameRider(f.seen.offer, seen.offer),
        )
      ) {
        this.tellGone(seen, turnKey);
      }
    }
  }

  private tellGone(seen: Seen, turnKey: string): void {
    const what = `${seen.offer.actionNamePt} em ${seen.target}`;
    const text =
      seen.turnKey !== turnKey
        ? `A vez passou: ${what} ficou sem resposta.`
        : `${what} não vale mais.`;
    this.gone.update((all) => [...all, { id: seen.offer.id, text }]);
  }

  /** The newest line of the log that answers the offer, written after it was first seen. */
  private async answerLine(seen: Seen): Promise<CombatLogEntry | undefined> {
    const known = await seen.known;
    const all = await this.lines(seen.encounterId, seen.offer);
    const line = all.find((l) => !known.includes(l.id) && !this.claimed.has(l.id));
    if (line) {
      this.claimed.add(line.id);
    }
    return line;
  }

  /** The log's lines that could answer the offer, the newest first; none when the log cannot be read. */
  private async lines(encounterId: string, o: HitRiderOffer): Promise<CombatLogEntry[]> {
    try {
      const res = await this.ctx.api.turn.log(this.ctx.campaignId(), encounterId);
      return res.rounds
        .flatMap((r) => r.entries)
        .filter(
          (l) =>
            l.kind === CombatLogKind.HIT_RIDER &&
            l.key === 'feature' &&
            l.actorId === o.attackerId &&
            l.targetId === o.targetId &&
            (!l.hitRider?.sourceNamePt || l.hitRider.sourceNamePt === o.actionNamePt),
        );
    } catch {
      return [];
    }
  }

  /** Sends the picks of one hit one after another: one refused leaves the others' answers standing. */
  async answer(hitId: string, picks: readonly FeaturePick[]): Promise<void> {
    if (this.ctx.calls.busy() || picks.length === 0) {
      return;
    }
    this.ctx.calls.busy.set(true);
    this.ctx.calls.error.set('');
    this.sending.set(hitId);
    this.errors.update((m) => new Map([...m].filter(([hit]) => hit !== hitId)));
    const refused: string[] = [];
    try {
      for (const pick of picks) {
        const why = await this.send(pick);
        if (why) {
          refused.push(picks.length > 1 ? `${pick.offer.actionNamePt}: ${why}` : why);
        }
      }
    } finally {
      if (refused.length > 0) {
        this.errors.update((m) => new Map(m).set(hitId, refused.join(' ')));
      }
      this.sending.set('');
      this.ctx.calls.busy.set(false);
    }
  }

  /** One answer; the words of a refusal, or `''`. */
  private async send({ offer, choice, distanceFt }: FeaturePick): Promise<string> {
    const e = this.ctx.encounter();
    // Gone since the card was drawn (the answer before closed it).
    if (!e || !features(e).some((o) => o.id === offer.id)) {
      return '';
    }
    try {
      const next = await this.ctx.api.turn.useHitRider(
        this.ctx.campaignId(),
        e.id,
        offer.id,
        choice,
        distanceFt,
      );
      this.answered.add(offer.id);
      if (choice !== HitRiderChoice.DECLINE) {
        this.closedWith(offer, next);
      }
      this.ctx.state().apply(next);
      const seen = this.seen.get(offer.id);
      const line = seen && choice !== HitRiderChoice.DECLINE && (await this.answerLine(seen));
      const note = line ? riderNote(line, offer.actionNamePt) : '';
      if (note) {
        this.ctx.note(note);
      }
      return '';
    } catch (err) {
      await this.ctx.calls.refreshAfter(err);
      if (encounterBlocked(err)?.reason !== EncounterBlockedReason.HIT_RIDER_OVER) {
        return combatErrorMessage(err);
      }
      // It is gone, not to be tried again: the read above takes the card; if it failed, the card goes here.
      const now = this.ctx.encounter();
      const seen = this.seen.get(offer.id);
      if (seen && now && features(now).some((o) => o.id === offer.id)) {
        this.answered.add(offer.id);
        this.over.update((all) => new Set(all).add(offer.id));
        this.tellGone(seen, seen.turnKey);
      }
      return '';
    }
  }

  /** The other offers the same answer closed (a once-a-turn rider): they go with no notice. */
  private closedWith(offer: HitRiderOffer, next: Encounter): void {
    for (const s of this.seen.values()) {
      if (sameRider(s.offer, offer) && !features(next).some((o) => o.id === s.offer.id)) {
        this.answered.add(s.offer.id);
      }
    }
  }
}
