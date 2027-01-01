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
import { encounterBlocked } from '../../../../core/combat/combat-errors';
import { hitRiderText } from '../../../../core/combat/combat-log-actions';
import type { CombatState } from '../../../../core/combat/combat-state';
import { isEffect, isPull, riderNote } from '../../../../core/combat/feature-rider-text';
import { GoneNotice } from './gone-notice';

/** One offer answered on the card: PUSH, PULL, APPLY or DECLINE, and how far when a distance was chosen. */
export interface FeaturePick {
  readonly offer: HitRiderOffer;
  readonly choice: HitRiderChoice;
  readonly distanceFt?: number;
}

export interface FeatureRiderContext {
  readonly api: Pick<CombatClient, 'turn'>;
  readonly calls: CombatCalls;
  readonly campaignId: () => string;
  readonly encounter: () => Encounter | null;
  readonly state: () => CombatState;
  /** The note of the turn (`groups__note`). */
  readonly note: (text: string) => void;
  /** Whether the panel that draws the note of the turn is on the page. */
  readonly onTurnPanel: () => boolean;
}

/**
 * One offer, from the moment it is first seen until it leaves the combat: an offer that comes back (the master undid its
 * answer) is a new one.
 */
interface Seen {
  readonly offer: HitRiderOffer;
  readonly encounterId: string;
  readonly turnKey: string;
  readonly target: string;
  /** The log lines that were there when it was first seen, none of them its answer; `null` when the log could not be read. */
  readonly known: Promise<ReadonlySet<string> | null>;
  /** This page's answer, sent and accepted. */
  mine?: HitRiderChoice;
  /** Its line of the log, once found. */
  line?: CombatLogEntry;
  /** Nothing more to say when it leaves. */
  done?: boolean;
}

const features = (e: Encounter) =>
  (e.hitRiders ?? []).filter((o) => o.kind === HitRiderKind.FEATURE);

const riderOf = (o: HitRiderOffer) => `${o.attackerId} ${o.actionKey}`;

const sameRider = (a: HitRiderOffer, b: HitRiderOffer) => riderOf(a) === riderOf(b);

const declined = (l: CombatLogEntry) => l.hitRider?.choice === HitRiderChoice.DECLINE;

/** Whether the line of the log could be the offer's: the same attacker, target and feature. */
const about = (l: CombatLogEntry, o: HitRiderOffer) =>
  l.actorId === o.attackerId &&
  l.targetId === o.targetId &&
  (!l.hitRider?.sourceNamePt || l.hitRider.sourceNamePt === o.actionNamePt);

/**
 * The offers of a feature's push, pull or lasting effect over the page's life: their answers, sent one after another, and the ones that left the
 * combat without an answer of this page. A page that opens later has seen none of them.
 */
export class FeatureRiderFlow {
  /** The hit whose answer is on its way (`hit_id`). */
  readonly sending = signal('');
  /** Why an answer was refused, by hit. */
  readonly errors = signal<ReadonlyMap<string, string>>(new Map());
  /** The offers that left without this page's answer, until "Entendi" or their turn is long past. */
  readonly gone = new GoneNotice();
  /** The hit whose refusal was just said: its own read of the combat may have brought the next turn. */
  private justRefused = '';
  /** The note of an answer where the turn's own panel is not on the page: drawn where the card was, until the turn passes. */
  readonly note = signal('');
  /** Offers the server said no longer count while the combat could not be read again: not drawn. */
  readonly over = signal<ReadonlySet<string>>(new Set());

  private readonly seen = new Map<string, Seen>();
  /** This page's answers whose line of the log was not found yet: no other offer may take it. */
  private owed: Seen[] = [];
  /** The log lines already taken as the answer of an offer. */
  private readonly claimed = new Set<string>();
  /** The riders seen to answer on each hit: an answer of one of their offers left another open. */
  private readonly eachHit = new Set<string>();
  private encounterId = '';
  private turnKey = '';

  constructor(private readonly ctx: FeatureRiderContext) {}

  /** A refusal is of the turn the page shows once it is said. */
  private dropOldErrors(): void {
    this.errors.update((m) => new Map([...m].filter(([hit]) => hit === this.justRefused)));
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
      this.owed = [];
      this.gone.clear();
      this.encounterId = active?.id ?? '';
    }
    if (turnKey !== this.turnKey) {
      this.turnKey = turnKey;
      this.note.set('');
      this.gone.turned();
      this.dropOldErrors();
    }
    this.justRefused = '';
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
          known: this.lines(active.id).then((all) => all && new Set(all.map((l) => l.id))),
        });
      }
    }
    const left = [...this.seen.values()].filter((s) => !open.some((o) => o.id === s.offer.id));
    for (const s of left) {
      this.seen.delete(s.offer.id);
      this.over.update((all) => new Set([...all].filter((id) => id !== s.offer.id)));
    }
    const untold = left.filter((s) => !s.done);
    if (untold.length > 0) {
      void this.tell(untold, turnKey);
    }
  }

  /** What became of the offers that left: the answer's note or the log's sentence, else the notice. */
  private async tell(left: readonly Seen[], turnKey: string): Promise<void> {
    const found: { seen: Seen; line: CombatLogEntry | null | undefined }[] = [];
    for (const seen of left) {
      found.push({ seen, line: await this.claim(seen) });
    }
    // The combat ended, or another began, while the log was read.
    if (this.encounterId !== left[0].encounterId) {
      return;
    }
    const applied = found.filter((f) => f.line && !declined(f.line));
    for (const { seen } of applied) {
      if ([...this.seen.values()].some((s) => sameRider(s.offer, seen.offer))) {
        this.eachHit.add(riderOf(seen.offer));
      }
    }
    for (const { seen, line } of found) {
      if (line) {
        // A note is of its turn: one the log gave only after it, or that went with it, would stay on the next.
        if (seen.turnKey === turnKey && this.turnKey === turnKey) {
          this.say(
            seen.mine === undefined
              ? `${line.actorLabel}${hitRiderText(line)}.`
              : riderNote(line, seen.offer.actionNamePt),
          );
        }
      } else if (line === null) {
        // The log could not be read: the page does not know how it ended, and says nothing.
        continue;
      } else if (
        // Closed by the answer to another offer of the same once-a-turn rider, within its turn.
        seen.turnKey !== turnKey ||
        this.eachHit.has(riderOf(seen.offer)) ||
        !applied.some((f) => sameRider(f.seen.offer, seen.offer))
      ) {
        this.tellGone(seen, turnKey);
      }
    }
  }

  private say(text: string): void {
    if (!text) {
      return;
    }
    if (this.ctx.onTurnPanel()) {
      this.ctx.note(text);
    } else {
      this.note.set(text);
    }
  }

  private tellGone(seen: Seen, turnKey: string): void {
    const what = `${seen.offer.actionNamePt} em ${seen.target}`;
    this.gone.add(seen.offer.id, what, seen.turnKey !== turnKey);
  }

  /**
   * The line of the log that answers the offer, written after it was first seen. This page's earlier answers take theirs
   * first. `undefined` when there is none, or the first read of the log failed; `null` when the log cannot be read now.
   */
  private async claim(seen: Seen): Promise<CombatLogEntry | null | undefined> {
    const known = await seen.known;
    const all = await this.lines(seen.encounterId);
    for (const s of new Set([...this.owed, seen])) {
      if (all) {
        s.line ??= await this.lineFor(s, all);
      }
      if (s.line) {
        this.claimed.add(s.line.id);
      }
    }
    this.owed = this.owed.filter((s) => !s.line);
    if (!all && !seen.line) {
      return null;
    }
    // With no first read an old line could pass for the answer: none counts.
    return known ? seen.line : undefined;
  }

  /** `all` comes newest first. This page's answer takes the oldest new line of its kind, another's the newest. */
  private async lineFor(s: Seen, all: readonly CombatLogEntry[]) {
    const known = await s.known;
    if (!known && s.mine === undefined) {
      return undefined;
    }
    const free = all.filter(
      (l) =>
        about(l, s.offer) &&
        !this.claimed.has(l.id) &&
        !known?.has(l.id) &&
        (s.mine === undefined || declined(l) === (s.mine === HitRiderChoice.DECLINE)),
    );
    return s.mine !== undefined && known ? free.at(-1) : free[0];
  }

  /** The log's lines of answered offers, the newest first; `null` when the log cannot be read. */
  private async lines(encounterId: string): Promise<CombatLogEntry[] | null> {
    try {
      const res = await this.ctx.api.turn.log(this.ctx.campaignId(), encounterId);
      return res.rounds
        .flatMap((r) => r.entries)
        .filter((l) => l.kind === CombatLogKind.HIT_RIDER && l.key === 'feature');
    } catch {
      return null;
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
    const refused: FeaturePick[] = [];
    try {
      for (const pick of picks) {
        if (!(await this.send(pick))) {
          refused.push(pick);
        }
      }
    } finally {
      if (refused.length > 0) {
        this.errors.update((m) => new Map(m).set(hitId, this.refusal(refused, picks.length)));
        this.justRefused = hitId;
      }
      this.sending.set('');
      this.ctx.calls.busy.set(false);
    }
  }

  /**
   * "Não foi possível empurrar Goblin 2. Nada mudou: tente de novo.", with the effect's name first when the hit has
   * several and the sentence does not say it.
   */
  private refusal(refused: readonly FeaturePick[], sent: number): string {
    const said = refused.map(({ offer, choice }) => {
      if (choice === HitRiderChoice.DECLINE) {
        return `Não foi possível dispensar ${offer.actionNamePt}.`;
      }
      const target = this.seen.get(offer.id)?.target ?? 'alguém';
      if (isEffect(offer)) {
        return `Não foi possível aplicar ${offer.actionNamePt} em ${target}.`;
      }
      const what = `${isPull(offer) ? 'puxar' : 'empurrar'} ${target}`;
      return sent > 1
        ? `${offer.actionNamePt}: não foi possível ${what}.`
        : `Não foi possível ${what}.`;
    });
    const tail = refused.length === sent ? 'Nada mudou: tente de novo.' : 'Tente de novo.';
    // Two offers of one feature refused the same way say it once.
    return `${[...new Set(said)].join(' ')} ${tail}`;
  }

  /** One answer; `false` when it was refused and may be tried again. */
  private async send({ offer, choice, distanceFt }: FeaturePick): Promise<boolean> {
    const e = this.ctx.encounter();
    const seen = this.seen.get(offer.id);
    // Gone since the card was drawn (the answer before closed it).
    if (!e || !features(e).some((o) => o.id === offer.id)) {
      return true;
    }
    try {
      const next = await this.ctx.api.turn.useHitRider(
        this.ctx.campaignId(),
        e.id,
        offer.id,
        choice,
        distanceFt,
      );
      // Still open in the reply: the answer is not in yet, and is told when the offer closes.
      const open = features(next).some((o) => o.id === offer.id);
      if (seen) {
        seen.mine = choice;
        seen.done = !open;
      }
      if (seen && !open) {
        if (choice !== HitRiderChoice.DECLINE) {
          this.closedWith(offer, next);
        }
        this.owed.push(seen);
      }
      this.ctx.state().apply(next);
      if (seen && !open) {
        const line = await this.claim(seen);
        if (line && this.encounterId === seen.encounterId) {
          this.say(riderNote(line, offer.actionNamePt));
        }
      }
      return true;
    } catch (err) {
      return this.gaveUp(err, offer, seen);
    }
  }

  /** After a failed answer: `true` when the offer no longer counts, which is not to be tried again. */
  private async gaveUp(err: unknown, offer: HitRiderOffer, seen: Seen | undefined) {
    await this.ctx.calls.refreshAfter(err);
    if (encounterBlocked(err)?.reason !== EncounterBlockedReason.HIT_RIDER_OVER) {
      return false;
    }
    // The read above takes the card; if it failed, the card goes here.
    const now = this.ctx.encounter();
    if (seen && now && features(now).some((o) => o.id === offer.id)) {
      seen.done = true;
      this.over.update((all) => new Set(all).add(offer.id));
      this.tellGone(seen, seen.turnKey);
    }
    return true;
  }

  /**
   * The other offers of the rider after an accepted answer: gone from the reply, the same answer closed them (a
   * once-a-turn rider) and they go with no notice; one still there, the rider answers on each hit. All are looked at
   * before any is closed.
   */
  private closedWith(offer: HitRiderOffer, next: Encounter): void {
    const others = [...this.seen.values()].filter(
      (s) => s.offer.id !== offer.id && sameRider(s.offer, offer),
    );
    const open = features(next);
    if (others.some((s) => open.some((o) => o.id === s.offer.id))) {
      this.eachHit.add(riderOf(offer));
    }
    if (!this.eachHit.has(riderOf(offer))) {
      for (const s of others) {
        s.done = true;
      }
    }
  }
}
