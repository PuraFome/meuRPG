import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { SESSION_ENDED } from '../../../core/connect/connect-errors';

/**
 * The sign-in ended in the middle of the game (#1848): the live page says so here, once, with the way back.
 * It says that the typed line is lost only while there is one.
 */
@Component({
  selector: 'app-signed-out-notice',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule],
  template: `
    @if (show()) {
      <div class="mr-notice mr-notice--warning" role="alert">
        <mat-icon aria-hidden="true">account_circle</mat-icon>
        <p>
          <strong>{{ sentence }}</strong>
          @if (typedLine()) {
            A mensagem digitada se perde ao entrar.
          }
        </p>
        <button matButton="filled" type="button" (click)="enter.emit()">Entrar</button>
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
    }

    .mr-notice {
      flex-wrap: wrap;
      align-items: center;
      margin-bottom: var(--mr-space-3);
    }

    p {
      flex: 1 1 14rem;
    }
  `,
})
export class SignedOutNotice {
  readonly show = input.required<boolean>();
  readonly typedLine = input(false);
  readonly enter = output<void>();

  protected readonly sentence = SESSION_ENDED;
}
