import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterRenderEffect,
  computed,
  inject,
  input,
  linkedSignal,
  output,
  signal,
  untracked,
} from '@angular/core';

import { type Encounter, type PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatUndone } from '../../../../core/combat/combat-undone';
import type { CombatState } from '../../../../core/combat/combat-state';
import { holdSecondTap } from '../attack-sheet/hold-second-tap';
import type { Attack } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { LastRoll, resultOf } from './npc-card-view';
import { hitPointsText, pendingCard } from './pending-damage-card';
import { NPC_RESULT } from './npc-result';
import { PendingDamages } from './pending-damages';

/** What was done with a damage: the words ("Dano de 13 aplicado.") and the combat after it, when the server sent it. */
export interface DamageOutcome {
  readonly pending: PendingDamage;
  readonly done: string;
  readonly after?: Encounter;
}

/** The one line over the form that came back: whom, what the roll gave and what was done, and the hit points left. */
export interface AttackLine {
  readonly head: string;
  readonly said: string;
  readonly hp: string;
}

/** The line of a damage that was done with; `own` is the result of the roll that opened it, when it is the last one here. */
function lineOf(
  { pending, done, after }: DamageOutcome,
  own: ReturnType<typeof resultOf>,
  now: Encounter,
  attackNamePt = '',
): AttackLine {
  const names = pendingCard(pending, after ?? now, [pending], [], []);
  return {
    head: own?.head || `${names.weapon || attackNamePt} em ${names.target}`,
    said: own ? `${own.said} ${done}` : done,
    hp: hitPointsText(after?.combatants.find((c) => c.id === pending.targetId)),
  };
}

/**
 * Where the last roll and the damage it owes stand on the master's card, right under the name. While a damage waits, it
 * takes the attack form's place (`waiting`); once applied or discarded, or after a miss, the form is back under one line.
 * It also holds back the second tap of a double click, which would fall on what took the place of what was tapped.
 */
@Component({
  selector: 'app-npc-outcome',
  imports: [NPC_RESULT, PendingDamages],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    :host {
      display: contents;
    }
  `,
  template: `
    <app-npc-result
      [result]="gone() ? null : result()"
      [line]="line()"
      [waiting]="waiting() || several()"
      [beside]="last()?.beside ?? ''"
    >
      <app-pending-damages
        [flat]="!!result() && !line()"
        [quiet]="!drawn().length && !several()"
        [headed]="!result()"
        (outcome)="done.set($event); several.set(!$event)"
        (awaitsSum)="awaitSum($event)"
        (settledNote)="settledNote.emit()"
        [pendings]="drawn()"
        [figureAttacks]="figureAttacks()"
        [encounter]="encounter()"
        [campaignId]="campaignId()"
        [state]="state()"
      />
    </app-npc-result>
    @if (result(); as r) {
      <app-hidden-reminder
        [campaignId]="campaignId()"
        [encounter]="encounter()"
        [attackerId]="subjectId()"
        [master]="!r.held"
        [state]="state()"
      />
    }
  `,
})
export class NpcOutcome {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly undone = inject(CombatUndone);

  readonly campaignId = input.required<string>();
  readonly encounter = input.required<Encounter>();
  readonly state = input.required<CombatState>();
  readonly subjectId = input.required<string>();
  /** The subject's damages that wait, and those a creature action draws itself. */
  readonly pendings = input.required<readonly PendingDamage[]>();
  readonly elsewhere = input.required<readonly string[]>();
  readonly last = input.required<LastRoll | null>();
  readonly result = input.required<ReturnType<typeof resultOf>>();
  readonly figureAttacks = input.required<{
    readonly attackerId: string;
    readonly attacks: readonly Attack[];
  } | null>();
  /** The options on screen, and whether a newer read of them is out. */
  readonly read = input.required<unknown>();
  readonly reading = input.required<boolean>();
  readonly settledNote = output<void>();

  /** What was done with the damage last settled here: a new roll, turn or undo forgets it. */
  protected readonly done = linkedSignal<unknown, DamageOutcome | null>({
    source: () => [this.subjectId(), this.last(), this.undone.count()],
    computation: () => null,
  });
  /** A card of several was what ended last: it says its own closing line, under the form. */
  protected readonly several = linkedSignal<unknown, boolean>({
    source: () => [this.subjectId(), this.last(), this.undone.count()],
    computation: () => false,
  });
  /** The damages to draw. The one just done with goes at once: the options that still list it are from before. */
  protected readonly drawn = computed(() => {
    const done = this.done()?.pending;
    return this.pendings().filter(
      (p) =>
        !this.elsewhere().includes(p.id) && !(p.id === done?.id && (p === done || this.reading())),
    );
  });
  /** The rolls made: two identical misses are still two views. */
  private readonly rolls = linkedSignal<LastRoll | null, number>({
    source: () => this.last(),
    computation: (_, before) => (before?.value ?? 0) + 1,
  });

  /** The damage of the roll just made, which the options may not list yet. */
  private readonly owed = computed(() => {
    const id = this.last()?.pending?.id;
    const result = this.result();
    return id && this.done()?.pending.id !== id && (result?.hit || result?.held) ? id : '';
  });
  private readonly listed = computed(() => this.drawn().some((p) => p.id === this.owed()));
  private readonly wasListed = linkedSignal<{ id: string; listed: boolean }, boolean>({
    source: () => ({ id: this.owed(), listed: this.listed() }),
    computation: (now, before) =>
      now.listed || (before?.source.id === now.id && before.value === true),
  });

  private readonly readAtRoll = linkedSignal<LastRoll | null, unknown>({
    source: () => this.last(),
    computation: () => untracked(() => this.read()),
  });
  /** The damage the roll owes was settled elsewhere: the options listed it and no longer do, or a read made after the roll
   * never had it. It is not said here: the form comes back with no line. */
  protected readonly gone = linkedSignal<
    { id: string; listed: boolean; missing: boolean },
    boolean
  >({
    source: () => {
      const newer = this.read() !== this.readAtRoll() && !this.reading();
      const id = this.owed();
      const listed = this.listed();
      return { id, listed, missing: !!id && !listed && (this.wasListed() || newer) };
    },
    computation: (now, before) =>
      now.missing || (!now.listed && before?.source.id === now.id && before.value === true),
  });

  /** A damage waits: the form gives it its place. */
  readonly waiting = computed(() => this.drawn().length > 0 || (!!this.owed() && !this.gone()));

  /** The line over the form, or `null` while the whole result shows (a damage waits, or a reaction holds the roll). */
  protected readonly line = computed<AttackLine | null>(() => {
    const result = this.result();
    // A duplicate struck is neither a hit nor a miss: the whole result stays, to say what became of it.
    if (this.waiting() || this.gone() || result?.duplicate?.struck) {
      return null;
    }
    const done = this.done();
    if (done) {
      const own = this.last()?.pending?.id === done.pending.id ? result : null;
      // A roll a reaction held has no result of its own: the attack is named from the sheet.
      const attack = this.figureAttacks()?.attacks.find((a) => a.key === done.pending.attackKey);
      return lineOf(done, own, this.encounter(), attack?.namePt);
    }
    return result && !result.held ? { head: result.head, said: result.said, hp: '' } : null;
  });

  /** The damage (its id) a take-out left waiting for a sum: its card gets the focus once it is drawn. */
  private readonly sumWanted = signal('');

  /** "Tirar" undid what was done with the damage: nothing is said of it any more, and it waits again. */
  awaitSum(id: string): void {
    this.done.set(null);
    this.sumWanted.set(id);
  }

  constructor() {
    holdSecondTap(() => {
      const pendings = this.drawn().map((p) => `${p.id}:${p.status}`);
      return [this.subjectId(), this.rolls(), this.waiting(), this.done()?.pending.id, ...pendings]
        .map(String)
        .join('|');
    });
    this.followTheMaster();
    // "Rolar ataque" leaves with the form when the damage takes its place: the focus goes to the result.
    afterRenderEffect(() => {
      const host = this.host.nativeElement;
      const page = host.ownerDocument;
      if (this.last() && this.waiting() && page.activeElement === page.body) {
        host.querySelector<HTMLElement>('app-npc-result')?.focus({ preventScroll: true });
      }
    });
  }

  /**
   * After the master's own press (a roll, a damage done with, a take-out) what it gave is brought into view, as little as
   * the page and the rail have to move, and the focus that left with the button goes on: to the chosen attack of the form
   * that came back, or to the sum that is now asked. What only arrives from the table moves nothing.
   */
  private followTheMaster(): void {
    const host = this.host.nativeElement;
    let rolled = 0;
    let settled: DamageOutcome | null = null;
    let show = false;
    const bring = (to: Element | null) =>
      to?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
    afterRenderEffect(() => {
      const rolls = this.rolls();
      const done = this.done();
      const waiting = this.waiting();
      const sum = this.sumWanted();
      // Read so that a head drawn later is found.
      this.line();
      this.drawn();
      if (rolls !== rolled) {
        rolled = rolls;
        show = !!this.last();
      }
      if (show || done !== settled) {
        const head = host.querySelector(
          'app-npc-result :is(.last, .res__head, .res__d20, .dmg__head, .dmg)',
        );
        show = !head;
        bring(head);
      }
      if (done !== settled) {
        settled = done;
        if (done) {
          const chosen = host.parentElement?.querySelector<HTMLElement>(
            'app-attack-choice input:checked',
          );
          this.focusAfter(
            (!waiting && chosen) || host.querySelector<HTMLElement>('app-npc-result'),
          );
        }
      }
      const head = sum && host.querySelector<HTMLElement>(`app-npc-result [data-sum="${sum}"]`);
      if (head) {
        this.sumWanted.set('');
        bring(head);
        this.focusAfter(head);
      }
    });
  }

  /** The focus, when it left with the button that was pressed (or is still in this card's result). */
  private focusAfter(next: HTMLElement | null): void {
    const page = this.host.nativeElement.ownerDocument;
    const on = page.activeElement;
    if (on === page.body || this.host.nativeElement.contains(on)) {
      next?.focus({ preventScroll: true });
    }
  }
}
