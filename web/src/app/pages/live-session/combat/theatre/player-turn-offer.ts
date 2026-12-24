import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { MasterOfferForm, type MasterOfferReads } from './master-offer-form';

/**
 * "Oferecer ataque de oportunidade" on a player's turn (#874): their commanded creature walked, and there is no NPC's card
 * with its "Mais ações" to open the form from.
 */
@Component({
  selector: 'app-player-turn-offer',
  imports: [MasterOfferForm, MatButtonModule, MatIconModule],
  template: `
    @let r = reads();
    @if (r.offers.offering()) {
      <app-master-offer-form [reads]="r" />
    } @else {
      <button
        matButton="outlined"
        type="button"
        class="open"
        [disabled]="!!r.offers.why()"
        [attr.aria-describedby]="r.offers.why() ? 'player-offer-why' : null"
        disabledInteractive
        (click)="open()"
      >
        <mat-icon aria-hidden="true">swords</mat-icon>Oferecer ataque de oportunidade
      </button>
      @if (r.offers.why()) {
        <p class="why" id="player-offer-why">{{ r.offers.why() }}</p>
      }
    }
  `,
  styleUrl: './player-turn-offer.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PlayerTurnOffer {
  readonly reads = input.required<MasterOfferReads>();

  protected open(): void {
    if (!this.reads().offers.why()) {
      this.reads().offers.open();
    }
  }
}
