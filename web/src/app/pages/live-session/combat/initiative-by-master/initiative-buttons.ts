import {
  ChangeDetectionStrategy,
  booleanAttribute,
  Component,
  computed,
  input,
  output,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { isPlayer } from '../../../../core/combat/combat-view';

/**
 * The master's two ways for a combatant without initiative: "Rolar por Brisa" (the app rolls with the character's own
 * bonus) and "Digitar pelo jogador". Used by the initiative list of the setup and by the order of a running fight, where
 * `stacked` draws them as the row's own buttons (two columns, the icon over the words).
 */
@Component({
  selector: 'app-initiative-buttons',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  host: { '[class.stacked]': 'stacked()' },
  template: `
    @if (rollable()) {
      <button matButton="outlined" type="button" [disabled]="busy()" (click)="roll.emit()">
        <mat-icon aria-hidden="true">casino</mat-icon>Rolar por {{ combatant().label }}
      </button>
    }
    <button matButton="outlined" type="button" (click)="type.emit()">
      @if (stacked()) {
        <mat-icon aria-hidden="true">edit</mat-icon>
      }Digitar pelo jogador
    </button>
  `,
  styles: `
    @use './stacked';

    :host {
      display: contents;
    }

    button {
      --mat-button-outlined-label-text-color: var(--mr-ink);
      /* A long name breaks inside its button, which grows: never cut, never over the other one. */
      max-width: 100%;
      height: auto;
      min-height: 44px;
      padding-block: 4px;
      overflow-wrap: anywhere;
    }

    :host(.stacked) {
      @include stacked.pair;
      margin-left: -40px;
    }
  `,
})
export class InitiativeButtons {
  readonly combatant = input.required<Combatant>();
  /** The master may roll in the app for a player (the campaign did not force physical dice). */
  readonly canRoll = input(false);
  readonly busy = input(false);
  readonly stacked = input(false, { transform: booleanAttribute });

  readonly roll = output<void>();
  readonly type = output<void>();

  protected readonly rollable = computed(() => this.canRoll() && isPlayer(this.combatant()));
}
