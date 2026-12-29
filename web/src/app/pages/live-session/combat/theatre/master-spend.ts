import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { ConnectError } from '@connectrpc/connect';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import {
  type Combatant,
  EncounterBlockedReason,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { STALE_CODES } from '../../../../core/combat/combat-calls';
import { CombatClient } from '../../../../core/combat/combat-client';
import { combatErrorMessage, encounterBlocked } from '../../../../core/combat/combat-errors';
import type { CombatState } from '../../../../core/combat/combat-state';
import { spendPlan } from '../../../../core/combat/theatre';
import { ofThe } from '../../../../core/combat/move-plan';
import type { JumpLimits } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { SURPRISED_UNAVAILABLE } from '../../../../core/combat/surprise';
import { MasterHides } from '../contest-master/master-hides';
import { PHONE_QUERY, mediaQuery } from '../../../../shared/map-view/media-query';
import { BesideNote } from './beside-note';
import { SpendChoice } from './spend-choice';
import { SpendRows } from './spend-rows';
import { SpendStepper } from './spend-stepper';

let nextId = 0;

/**
 * The master's "Gastar movimento" for an NPC (RN-25, E10-04 state 2): the movement the NPC has, as a bar, and a number to spend in steps of
 * 1,5 m. It is the master's word: the app checks no path, only that the sum never passes what the turn has (the server). The plus stops at
 * what is left; once nothing is left the button is dashed and says why. A creature with jump limits may also "Saltar" (#1170): the master
 * reads the limit and is not held by it, nor by a Prone creature, which still crawls at double cost. Inside the NPC's card, under its chips.
 */
@Component({
  selector: 'app-master-spend',
  imports: [BesideNote, MatButtonModule, MatIconModule, SpendRows, SpendStepper],
  template: `
    <section class="move" aria-labelledby="ms-title">
      <div class="move__head">
        <h3 class="move__title" id="ms-title">Movimento</h3>
        <span class="move__hint">Sem mapa: só o número</span>
      </div>
      @if (!surprised()) {
        <span class="bar" role="img" [attr.aria-label]="'Restam ' + plan().left + ' de ' + plan().total">
          <span class="bar__fill" [style.width.%]="plan().leftPercent"></span>
        </span>
      }
      @if (surprised()) {
        <p class="move__why">{{ unavailable }}</p>
      }
      <div class="mr-live" role="status">
        @if (left(); as said) {
          <app-beside-note [text]="said" />
        }
      </div>
      @if (!surprised() && subject().movementLeftFt > 0) {
        <app-spend-rows [choice]="choice" [busy]="busy()" />
      }
      @if (surprised()) {
      } @else if (subject().movementLeftFt > 0 && !view().spent) {
        @if (view().jumping) {
          <p class="move__limit" role="status">Limite {{ ofSubject() }}: <b>{{ view().limitText }}</b>. Para você, vale o número que escolher.</p>
        }
        <div class="move__row">
          <span class="move__cap" role="status" [id]="capId">{{ caption() }}</span>
          <app-spend-stepper [view]="view()" [fill]="phone()" [busy]="busy()" [label]="stepperLabel()" [describedBy]="capId" (step)="choice.step($event)" />
          <button matButton="outlined" type="button" class="move__go" [disabled]="busy() || !view().can" (click)="spend()">
            @if (view().jumping) {
              <mat-icon aria-hidden="true">north_east</mat-icon>
            }
            {{ view().jumping ? 'Saltar' : 'Gastar movimento' }}
          </button>
        </div>
      } @else {
        <div class="move__row">
          <button matButton="outlined" type="button" class="move__go mr-button--off" disabled disabledInteractive aria-describedby="ms-why">Gastar movimento</button>
          <span class="move__why" id="ms-why">{{ subject().label }} já gastou todo o movimento.</span>
        </div>
      }
      @if (error()) {
        <p class="move__error" role="alert"><mat-icon aria-hidden="true">error</mat-icon>{{ error() }}</p>
      }
    </section>
  `,
  styleUrl: './master-spend.scss',
})
export class MasterSpend {
  private readonly api = inject(CombatClient);
  private readonly hides = inject(MasterHides);
  protected readonly surprised = computed(() => this.hides.isSurprised(this.subject().id));
  protected readonly unavailable = SURPRISED_UNAVAILABLE;

  readonly campaignId = input.required<string>();
  readonly encounterId = input.required<string>();
  /** The NPC on turn. */
  readonly subject = input.required<Combatant>();
  readonly state = input.required<CombatState>();
  /** The subject's jumps (`GetTurnOptions`); without them there is no "Saltar". */
  readonly jumps = input<JumpLimits | null | undefined>(null);

  /** On a phone the stepper and the button have one width. */
  protected readonly phone = mediaQuery(PHONE_QUERY);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  /** "Orc saiu de perto de Lira.", after the movement just spent; the next turn clears it, and so does the mark coming back. */
  protected readonly left = computed(() => this.state().movedAwayText(this.subject().id));
  protected readonly choice = new SpendChoice(
    () => this.subject(),
    () => this.jumps(),
    true,
    () => this.error.set(''),
  );
  protected readonly view = this.choice.view;
  protected readonly capId = `ms-cap-${nextId++}`;
  protected readonly plan = computed(() => spendPlan(this.subject()));
  protected readonly ofSubject = computed(() => ofThe([this.subject().label]));
  /** The master's walk line says "Gastar," before the steps; a crawl and a jump say their own. */
  protected readonly caption = computed(() => {
    const v = this.view();
    return v.jumping || v.crawling ? v.caption : 'Gastar, em passos de 1,5 m';
  });
  protected readonly stepperLabel = computed(
    () => `Quanto ${this.subject().label} ${this.view().jumping ? 'saltou' : 'gastou'}`,
  );

  constructor() {
    // Each NPC, and each turn, starts at one step; a refresh of the same turn keeps the number.
    let of = '';
    effect(() => {
      const s = this.subject();
      const id = `${s.id}:${this.state().encounter()?.round}`;
      if (id !== of) {
        of = id;
        untracked(() => {
          this.choice.reset();
          this.error.set('');
        });
      }
    });
  }

  /** A refusal that means the screen is stale reads the combat again before it says so. */
  private async reread(err: unknown): Promise<void> {
    // A lost answer (Unavailable, DeadlineExceeded) too: the server may have spent it, and the next press reads first.
    if (STALE_CODES.has(ConnectError.from(err).code)) {
      try {
        this.state().apply(await this.api.turn.get(this.campaignId()));
      } catch {
        // The stream's next read brings it.
      }
    }
  }

  protected async spend(): Promise<void> {
    if (!this.view().can || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const { distanceFt, jump } = this.choice.request();
      const res = await this.api.moves.spendMovement(
        this.campaignId(),
        this.encounterId(),
        this.subject().id,
        distanceFt,
        this.choice.key,
        jump,
      );
      this.state().apply(res.encounter);
      this.state().noteLeft(res.encounter, this.subject().id, res.leftIds ?? []);
      this.choice.reset();
    } catch (err) {
      await this.reread(err);
      const left = this.plan().left;
      const blocked = encounterBlocked(err);
      this.error.set(
        blocked?.reason === EncounterBlockedReason.TOO_FAR
          ? `Só restam ${left}. Escolha menos.`
          : combatErrorMessage(err, 'gastar o movimento'),
      );
    } finally {
      this.busy.set(false);
    }
  }
}
