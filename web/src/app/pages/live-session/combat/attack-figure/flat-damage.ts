import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';

/** A damage with no die (#1034): nobody rolls or types one. Draws nothing while `amount` is `null`. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-flat-damage',
  imports: [MatButtonModule],
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-2);
    }
    p {
      margin: 0;
      color: var(--mr-ink-muted);
    }
    button {
      min-height: 44px;
    }
    :host(.none) {
      display: none;
    }
  `,
  host: { '[class.none]': 'amount() === null' },
  template: `
    @if (amount() !== null) {
      <p>Dano fixo de {{ amount() }}: não há dado para rolar.</p>
      <button matButton="outlined" type="button" [disabled]="busy()" (click)="ask.emit()">Calcular o dano</button>
    }
  `,
})
export class FlatDamage {
  readonly amount = input.required<number | null>();
  readonly busy = input(false);
  readonly ask = output<void>();
}
