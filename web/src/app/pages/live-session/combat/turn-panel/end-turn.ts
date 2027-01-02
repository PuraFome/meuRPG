import {
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { DOCUMENT } from '@angular/common';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant, PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { TurnHold } from '../../../../core/combat/turn-hold';
import { EndHold } from './end-hold';
import { focusRider } from '../hit-rider/rider-focus';
import { Undecided } from '../turn-holds';
import { endTurnIsPrimary } from '../../../../core/combat/combat-options';
import { cannotAct } from '../../../../core/combat/conditions';

let nextId = 0;

/**
 * "Encerrar turno" of the player (E6-06, E6-14, timeline.md decision 2): an
 * outline while the Ação or the Ação bônus is still available or something is
 * left to make, the filled button once neither is so. Where the screen has it as
 * its one filled button (`filled`), as on the phone's bar, it is always filled.
 * With beams or strikes still to make, attacks left or the Ação unused it asks
 * in place ("Ainda tem ação disponível. Encerrar mesmo?"), the focus on the safe
 * "Voltar"; with an offer undecided the question names it, and "Decidir" leads to its card. It stands in the pinned bar on a phone and in the turn card on a
 * laptop. A tap that comes while the turn's options are being read again after a
 * change (`settling`: an action just spent) waits for them, so it never asks
 * about an action the server already counted. While something holds the turn (`hold`) the button is off and the
 * reason stands by it (`EndHold`).
 */
@Component({
  selector: 'app-end-turn',
  imports: [EndHold, MatButtonModule, MatIconModule],
  template: `
    @if (asking()) {
      <div class="ask" role="alertdialog" aria-labelledby="end-ask">
        <p class="ask__text" id="end-ask">{{ question() }}</p>
        <button #safe matButton="outlined" type="button" class="ask__btn" (click)="back()">
          {{ pending() ? 'Decidir' : 'Voltar' }}
        </button>
        <button matButton="outlined" type="button" class="ask__btn ask__go" [disabled]="busy()" (click)="confirm()">
          {{ label() }}
        </button>
      </div>
    } @else {
      <app-end-hold #why [hold]="hold()" [busy]="busy()" (roll)="roll.emit($event)">
        <button
          #open
          matButton="outlined"
          type="button"
          class="end"
          [class.end--filled]="!hold() && (primary() || filled())"
          [class.end--block]="block()"
          [class.mr-button--off]="!!hold()"
          [disabled]="busy() || !!hold() || queued()"
          disabledInteractive
          [attr.aria-busy]="queued() || null"
          [attr.aria-describedby]="hold() ? why.whyId() : null"
          (click)="press()"
        >
          <mat-icon aria-hidden="true">flag</mat-icon>{{ label() }}
        </button>
      </app-end-hold>
    }
  `,
  styles: `
    :host {
      display: block;
    }

    .end {
      --mat-button-outlined-container-height: 48px;
      --mat-button-outlined-label-text-color: var(--mr-ink);
    }

    .end--block {
      width: 100%;
    }

    .end--filled {
      --mat-button-outlined-disabled-label-text-color: var(--mr-on-accent);
      --mat-button-outlined-container-color: var(--mr-accent);
      --mat-button-outlined-label-text-color: var(--mr-on-accent);
      --mat-button-outlined-outline-color: var(--mr-accent);
      background: var(--mr-accent);
    }

    .ask {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 10px;
    }

    .ask__text {
      flex: 1 1 100%;
      margin: 0;
      font-weight: 700;
    }

    .ask__btn {
      --mat-button-outlined-container-height: 48px;
      @media (min-width: 768px) {
        --mat-button-outlined-container-height: 44px;
      }
      --mat-button-outlined-label-text-color: var(--mr-ink);
      --mat-button-outlined-outline-color: var(--mr-control-line);
      flex: 1 1 0;
      min-width: max-content;
      white-space: nowrap;
    }

    .ask__go {
      --mat-button-outlined-label-text-color: var(--mr-accent-text);
    }
  `,
})
export class EndTurn {
  protected readonly id = `end-turn-${nextId++}`;
  private readonly injector = inject(Injector);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly doc = inject(DOCUMENT);
  private readonly undecided = inject(Undecided, { optional: true });
  /** The offers still to decide, which the question names (#1917). */
  protected readonly pending = computed(() => this.undecided?.names() ?? '');

  readonly own = input.required<
    Pick<Combatant, 'actionUsed' | 'bonusActionUsed'> & Partial<Pick<Combatant, 'conditions'>>
  >();
  /** Extra Attack: the attacks left once the first spent the action. */
  readonly attacksLeft = input(0);
  /** The beams or strikes still to make (`stillToMakeWords`), `''` when there is none. */
  readonly stillToMake = input('');
  readonly busy = input(false);
  /** The button's words: "Encerrar turno", or "Encerrar a vez do Nanquim" for a creature of the player's (E9-12). */
  readonly label = input('Encerrar turno');
  /** Full width (the phone's bar). */
  readonly block = input(false);
  /** The one filled button of the band, whatever the turn still has (584-02). */
  readonly filled = input(false);
  /** Why the turn cannot end, or `null`. */
  readonly hold = input<TurnHold | null>(null);
  /** The character is surprised (W7-X): the turn only passes ("Passar o turno"), with nothing to ask, as nothing is available. */
  readonly surprised = input(false);
  /**
   * The turn's options are being read again after a change of the combat (`TurnOptionsState.settling`):
   * `attacksLeft` may still be the one from before the action just spent.
   */
  readonly settling = input(false);
  /** The options could not be read (`TurnOptionsState.unread`): a used action does not say that nothing is left, so it asks. */
  readonly unread = input(false);

  readonly endTurn = output<void>();
  readonly roll = output<PendingDamage>();

  protected readonly asking = signal(false);
  /** A tap that came while the options were settling: it is decided as soon as they are fresh (a moment). */
  protected readonly queued = signal(false);
  protected readonly primary = computed(
    () =>
      this.surprised() ||
      cannotAct(this.own()) ||
      (endTurnIsPrimary(this.own()) && this.nothingLeft()),
  );
  protected readonly question = computed(() => {
    const left = this.somethingLeft() ? this.leftSentence() : '';
    const pending = this.pending() ? `Falta decidir: ${this.pending()}.` : '';
    const said = [left, pending].filter(Boolean).join(' ');
    return said ? `${said} Encerrar mesmo?` : `${this.label()}?`;
  });
  private readonly safe = viewChild('safe', { read: ElementRef<HTMLButtonElement> });
  private readonly open = viewChild('open', { read: ElementRef<HTMLButtonElement> });

  constructor() {
    // Something came to hold the turn: a question about ending it, or a tap that waits, goes for good.
    effect(() => {
      if (this.hold()) {
        untracked(() => {
          // A question that had the focus hands it to the button.
          if (this.asking() && this.host.nativeElement.contains(this.doc.activeElement)) {
            afterNextRender(() => this.open()?.nativeElement.focus(), { injector: this.injector });
          }
          this.queued.set(false);
          this.asking.set(false);
        });
      }
    });
    effect(() => {
      if (this.queued() && !this.settling()) {
        untracked(() => {
          this.queued.set(false);
          this.decide();
        });
      }
    });
  }

  protected press(): void {
    if (this.settling()) {
      this.queued.set(true);
      return;
    }
    this.decide();
  }

  /** No attack of the action, beam or strike is left to make. */
  private nothingLeft(): boolean {
    return this.attacksLeft() === 0 && !this.stillToMake();
  }

  /** The action, an attack, a beam or a strike is still there to use, as far as it is known. */
  private somethingLeft(): boolean {
    return !(
      this.surprised() ||
      cannotAct(this.own()) ||
      (this.own().actionUsed && (this.nothingLeft() || this.unread()))
    );
  }

  private leftSentence(): string {
    if (this.stillToMake()) {
      return this.stillToMake();
    }
    const left = this.attacksLeft();
    return this.own().actionUsed && left > 0
      ? `Ainda tem ${left} ${left === 1 ? 'ataque' : 'ataques'} desta ação.`
      : 'Ainda tem ação disponível.';
  }

  /** Ends the turn, or asks first when something is still there to use or to decide. */
  private decide(): void {
    if (this.hold()) {
      return;
    }
    const idle = this.surprised() || cannotAct(this.own());
    const unsure = !idle && this.own().actionUsed && this.unread();
    if (!this.somethingLeft() && !unsure && !this.pending()) {
      this.endTurn.emit();
      return;
    }
    this.asking.set(true);
    afterNextRender(() => this.safe()?.nativeElement.focus(), { injector: this.injector });
  }

  protected back(): void {
    this.asking.set(false);
    if (this.pending()) {
      focusRider(this.doc);
    }
  }

  protected confirm(): void {
    this.asking.set(false);
    this.endTurn.emit();
  }
}
