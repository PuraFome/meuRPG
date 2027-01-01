import { Injector, afterNextRender, inject, signal, type WritableSignal } from '@angular/core';

import type { Encounter, PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { article } from '../../../../core/combat/combat-log';
import { type DamageCard, type Done, settledLine } from '../../../../core/combat/damage-cards';
import type { CombatState } from '../../../../core/combat/combat-state';
import { goneError } from '../../../../core/combat/gone-errors';
import { applyHeldReason } from '../../../../core/combat/reaction-master';
import { newKey } from '../../../../core/connect/idempotency';
import { runBusy } from '../../../../shared/sheet/run-busy';
import { landedAmount, totalOf } from './pending-damage-card';

/** The whole damage the concentration save of this apply is for, as the server's open question says it (what the
 * temporary hit points absorbed and the other damages of the same cast included), or `undefined` with no question. */
function blowOf(e: Encounter, p: PendingDamage, applied: PendingDamage): number | undefined {
  return (e.reactionWindows ?? [])
    .flatMap((w) =>
      w.reactorId === p.targetId && w.prompt.case === 'concentrationSave' ? [w.prompt.value] : [],
    )
    .filter((q) => q.dc === applied.concentrationDc)
    .at(-1)?.damageTaken;
}

/** "Toren está concentrado em Bênção. Teste de Constituição, 30 de dano, CD 15. ..." */
function reminderFor(
  dc: number | undefined,
  target:
    { label: string; concentrationSpellNamePt: string; hitPointsCurrent?: number } | undefined,
  damage: number | undefined,
): string {
  // At 0 hit points the concentration has ended: there is nothing to remind of.
  if (dc === undefined || !target?.concentrationSpellNamePt || target.hitPointsCurrent === 0) {
    return '';
  }
  const he = article(target.label) === 'a' ? 'ela' : 'ele';
  const blow = damage === undefined ? '' : `${damage} de dano, `;
  return `${target.label} está concentrad${article(target.label) === 'a' ? 'a' : 'o'} em ${target.concentrationSpellNamePt}. Teste de Constituição, ${blow}CD ${dc}. O app só lembra: se ${he} falhar, encerre a concentração em "Condições…".`;
}

/** What the calls read and write of the card that makes them. */
export interface DamageCallsHost {
  readonly campaignId: () => string;
  readonly encounter: () => Encounter;
  readonly state: () => CombatState;
  readonly ignored: (id: string) => readonly string[] | undefined;
  readonly host: HTMLElement;
  /** What was just settled, for the live region. */
  readonly settled: WritableSignal<string>;
  readonly discarding: WritableSignal<string | null>;
  /** The damage whose number is being typed. */
  readonly other: WritableSignal<string | null>;
  readonly settledNote: () => void;
}

/** "Aplicar" and "Não aplicar" of one damage or of the several of a card, one call for each. Build it in an injection
 * context. */
export class DamageCalls {
  private readonly api = inject(CombatClient);
  private readonly injector = inject(Injector);
  private readonly keys = new Map<string, string>();

  readonly busy = signal(false);
  readonly error = signal('');
  /** The card whose calls the error is of; `''` for a single damage's. */
  readonly errorAt = signal('');
  /** The damage of the last request, as it was then: a refusal is about that state of it. */
  readonly tried = signal<PendingDamage | null>(null);
  /** The reminders after a hit on those who concentrate (RN-22): the save DC, one for each. */
  readonly reminders = signal<readonly string[]>([]);
  /** What became of the damages settled here or applied by the roll. */
  readonly done = signal<ReadonlyMap<string, Done>>(new Map());

  constructor(private readonly h: DamageCallsHost) {}

  keyFor(id: string): string {
    let key = this.keys.get(id);
    if (!key) {
      key = newKey();
      this.keys.set(id, key);
    }
    return key;
  }

  /** The answer came: the next request for the same damage is a new one (after "Desfazer" the same pending damage is
   * rolled or applied again), so it gets a new key. A key kept would make the server replay the old answer, whose combat
   * is older than the one on screen and is dropped: the panel would stay as it was. */
  renewKey(name: string): void {
    this.keys.delete(name);
  }

  async run(p: PendingDamage, work: () => Promise<void>, card = ''): Promise<void> {
    if (this.busy()) {
      return;
    }
    this.tried.set(p);
    this.errorAt.set(card);
    await runBusy(this.busy, this.error, work, (err) =>
      this.error.set(goneError('damage', err, p.healing ? 'resolver a cura' : 'resolver o dano')),
    );
  }

  record(id: string, what: Done): void {
    this.done.update((all) => new Map(all).set(id, what));
  }

  /** "Aplicar 5 de dano", or, with `amount`, the master's own number (RN-02). */
  apply(p: PendingDamage, amount?: number): Promise<void> {
    if (applyHeldReason(this.h.encounter(), p)) {
      return Promise.resolve(); // the button is off but still focusable
    }
    return this.run(p, async () => {
      this.reminders.set([]);
      const { name, total, answer } = this.request(p, amount);
      const res = await answer;
      // What landed is the server's number.
      const done = amount ?? landedAmount(res.pending) ?? total;
      this.took(p, name, res, done);
      const target = res.encounter.combatants.find((c) => c.id === p.targetId);
      const hp =
        target?.hitPointsMax !== undefined
          ? ` ${target.label}: ${target.hitPointsCurrent ?? 0} de ${target.hitPointsMax} PV.`
          : '';
      this.h.settled.set(
        amount === undefined || amount === total
          ? `Dano de ${done} aplicado.${hp}`
          : `${done} de dano ${done === 1 ? 'aplicado' : 'aplicados'} (o dado deu ${total}).${hp}`,
      );
    });
  }

  discard(p: PendingDamage): Promise<void> {
    return this.run(p, async () => {
      await this.sendDiscard(p);
      this.h.discarding.set(null);
      this.h.settled.set(`Dano de ${totalOf(p, this.h.ignored(p.id))} descartado.`);
      this.reminders.set([]);
    });
  }

  /** Every member of a card that waits, or `one` of them (with the master's own number). */
  applyMembers(card: DamageCard, one?: { p: PendingDamage; amount?: number }): Promise<void> {
    return this.several(card, one?.p, async (p) => {
      const { name, total, answer } = this.request(p, one?.amount);
      const res = await answer;
      this.took(p, name, res, one?.amount ?? landedAmount(res.pending) ?? total);
    });
  }

  discardMembers(card: DamageCard, one?: PendingDamage): Promise<void> {
    return this.several(card, one, (p) => this.sendDiscard(p));
  }

  /** The line that stays when no member of a card waits any more. */
  finish(card: DamageCard): void {
    const done = this.done();
    if (card.members.every((m) => done.has(m.p.id))) {
      const applied = card.members
        .filter((m) => done.get(m.p.id) !== 'skipped')
        .map((m) => this.h.encounter().combatants.find((c) => c.id === m.p.targetId)?.label ?? '');
      this.h.discarding.set(null);
      this.h.settled.set(settledLine(applied, card.members[0].p.healing));
      this.focus('.settled');
    }
  }

  /** One `ApplyPendingDamage`, each damage with its own key. The answer is read by `took`, right where it is awaited. */
  private request(p: PendingDamage, amount?: number) {
    const ignore = this.h.ignored(p.id) ?? [];
    const name = `apply:${p.id}:${amount ?? 'rolled'}:${ignore.join(',')}`;
    const answer = this.api.attacks.applyDamage(
      this.h.campaignId(),
      this.h.encounter().id,
      p.id,
      amount,
      this.keyFor(name),
      ignore,
    );
    return { name, total: totalOf(p, ignore), answer };
  }

  /** Keeps what the damage took for its row and reminds of a concentration. */
  private took(
    p: PendingDamage,
    name: string,
    res: Awaited<ReturnType<CombatClient['attacks']['applyDamage']>>,
    landed: number,
  ): void {
    this.renewKey(name);
    this.record(p.id, landed);
    this.h.state().apply(res.encounter);
    this.h.other.set(null);
    const target = res.encounter.combatants.find((c) => c.id === p.targetId);
    const reminder = reminderFor(
      res.pending.concentrationDc,
      target,
      blowOf(res.encounter, p, res.pending),
    );
    if (reminder) {
      this.reminders.update((all) => [...all, reminder]);
    }
    this.h.settledNote();
  }

  private async sendDiscard(p: PendingDamage): Promise<void> {
    const res = await this.api.attacks.discardDamage(
      this.h.campaignId(),
      this.h.encounter().id,
      p.id,
    );
    this.record(p.id, 'skipped');
    this.h.state().apply(res.encounter);
    this.h.settledNote();
  }

  /** The calls of several rows, one after the other in the order of the fight; the first failure stops them. */
  private several(
    card: DamageCard,
    one: PendingDamage | undefined,
    send: (p: PendingDamage) => Promise<unknown>,
  ): Promise<void> {
    const waiting = card.members.filter((m) => m.done === undefined && !m.away).map((m) => m.p);
    const damages = one ? [one] : waiting;
    const first = damages.find((p) => !applyHeldReason(this.h.encounter(), p));
    if (!first) {
      return Promise.resolve();
    }
    return this.run(
      first,
      async () => {
        this.reminders.set([]);
        for (const p of damages) {
          this.tried.set(p);
          await send(p);
          this.focusNext(card, p.id);
        }
        this.finish(card);
      },
      card.key,
    );
  }

  /** The row that asked is done: the focus goes to the next one that waits. */
  private focusNext(card: DamageCard, id: string): void {
    const done = this.done();
    const at = card.members.findIndex((m) => m.p.id === id);
    const next = [...card.members.slice(at + 1), ...card.members.slice(0, at)].find(
      (m) => !done.has(m.p.id),
    );
    if (next) {
      this.focus(`[data-row-menu="${next.p.id}"]`);
    }
  }

  private focus(selector: string): void {
    afterNextRender(() => this.h.host.querySelector<HTMLElement>(selector)?.focus(), {
      injector: this.injector,
    });
  }
}
