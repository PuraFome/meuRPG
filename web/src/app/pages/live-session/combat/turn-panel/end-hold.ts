import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { MASTER_WAIT_NOTE_ID } from '../../../../core/combat/reactions';
import { owedVerb } from '../../../../core/combat/owed-damage';
import type { TurnHold } from '../../../../core/combat/turn-hold';
import { Undecided } from '../turn-holds';

let nextId = 0;

/**
 * The end button (projected) with why it cannot be pressed (#1917), or what refused the press nobody foresaw: over it
 * under 1024 px, under it from there, and beside it the roll that is owed. The region is on the page before anything arrives, so what arrives is read. The
 * master's wait takes the id the rows it holds point to.
 */
@Component({
  selector: 'app-end-hold',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  template: `
    <div class="why" role="status" [id]="whyId()">
      @if (hold(); as h) {
        <p class="why__text">
          <mat-icon aria-hidden="true">{{ h.owed ? 'warning' : 'hourglass_top' }}</mat-icon>
          <span><b>{{ h.lead }}</b>{{ h.rest }}</span>
        </p>
      } @else if (refused(); as text) {
        <p class="why__text">
          <mat-icon aria-hidden="true">error</mat-icon>
          <span>{{ text }}</span>
        </p>
      }
    </div>
    <div class="pair" [class.pair--two]="!!offer()">
      <ng-content />
      @if (offer(); as owed) {
        <button matButton="filled" type="button" disabledInteractive [disabled]="busy()" (click)="open(owed.damage)">
          {{ verb(owed) }}
        </button>
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-width: 0;
    }

    .why {
      @media (min-width: 1024px) {
        order: 1;
      }
    }

    .why__text {
      display: flex;
      align-items: flex-start;
      gap: 8px;
      margin: 0 0 8px;
      font-size: var(--mr-font-14);
      overflow-wrap: anywhere;

      @media (min-width: 1024px) {
        margin: 8px 0 0;
      }
    }

    .why__text mat-icon {
      flex: none;
      width: 18px;
      height: 18px;
      font-size: var(--mr-font-18);
    }

    .pair--two {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(min(100%, 160px), 1fr));
      gap: 10px;
      align-items: center;
    }

    .pair--two button {
      min-height: 48px;
    }
  `,
})
export class EndHold {
  readonly hold = input<TurnHold | null>(null);
  readonly busy = input(false);
  /** "Rolar o dano" of the damage that holds the turn. */
  readonly roll = output<PendingDamage>();

  private readonly undecided = inject(Undecided, { optional: true });
  protected readonly refused = computed(() => this.undecided?.refused() ?? '');
  private readonly ownId = `end-hold-${nextId++}`;
  readonly whyId = computed(() => (this.hold()?.master ? MASTER_WAIT_NOTE_ID : this.ownId));
  protected readonly offer = computed(() => (this.hold()?.button ? this.hold()!.owed : null));
  protected readonly verb = owedVerb;

  protected open(damage: PendingDamage): void {
    // `disabledInteractive` keeps the button focusable, so the click still arrives.
    if (!this.busy()) {
      this.roll.emit(damage);
    }
  }
}
