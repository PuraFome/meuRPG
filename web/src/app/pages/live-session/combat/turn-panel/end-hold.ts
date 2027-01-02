import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { MASTER_WAIT_NOTE_ID } from '../../../../core/combat/reactions';
import type { TurnHold } from '../../../../core/combat/turn-hold';

let nextId = 0;

/**
 * The end button (projected) with why it cannot be pressed (#1917): over it under 1024 px, under it from there, and
 * beside it the roll that is owed. The region is on the page before anything arrives, so what arrives is read. The
 * master's wait takes the id the rows it holds point to.
 */
@Component({
  selector: 'app-end-hold',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  template: `
    @if (!silent()) {
      <div class="why" role="status" [id]="whyId()">
        @if (hold(); as h) {
          <p class="why__text">
            <mat-icon aria-hidden="true">{{ h.damage ? 'warning' : 'hourglass_top' }}</mat-icon>
            <span><b>{{ h.lead }}</b>{{ h.rest }}</span>
          </p>
        }
      </div>
    }
    <div class="pair" [class.pair--two]="!silent() && !!hold()?.damage">
      <ng-content />
      @if (!silent() && hold(); as h) {
        @if (h.damage; as damage) {
          <button matButton="filled" type="button" disabledInteractive [disabled]="busy()" (click)="open(damage)">
            {{ h.verb }}
          </button>
        }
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
  /** A copy of the button that no screen shows: it says nothing. */
  readonly silent = input(false);
  /** "Rolar o dano" of the damage that holds the turn. */
  readonly roll = output<PendingDamage>();

  private readonly ownId = `end-hold-${nextId++}`;
  readonly whyId = computed(() =>
    this.hold()?.kind === 'master' ? MASTER_WAIT_NOTE_ID : this.ownId,
  );

  protected open(damage: PendingDamage): void {
    // `disabledInteractive` keeps the button focusable, so the click still arrives.
    if (!this.busy()) {
      this.roll.emit(damage);
    }
  }
}
