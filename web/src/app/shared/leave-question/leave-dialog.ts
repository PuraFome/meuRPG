import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';

import { DocDialog } from '../doc-dialog/doc-dialog';
import type { LeaveQuestion } from './leave-question';

/** "Sair sem salvar?", while the page's `LeaveQuestion` waits for an answer. Esc is "Continuar editando". */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-leave-question',
  imports: [DocDialog, MatButtonModule],
  template: `
    @if (leave().question(); as words) {
      <app-doc-dialog
        icon="edit_off"
        heading="Sair sem salvar?"
        [subtitle]="words.lost"
        (closed)="leave().answer(false)"
      >
        <p class="detail">{{ words.detail }}</p>
        <button dialogFooter matButton type="button" (click)="leave().answer(false)">
          Continuar editando
        </button>
        <button
          dialogFooter
          matButton="outlined"
          type="button"
          class="discard"
          (click)="leave().answer(true)"
        >
          Sair e descartar
        </button>
      </app-doc-dialog>
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    .detail {
      margin: 0;
    }

    .discard {
      color: var(--mr-danger-ink);
      border-color: var(--mr-danger-ink);
    }
  `,
})
export class LeaveDialog {
  readonly leave = input.required<LeaveQuestion>();
}
