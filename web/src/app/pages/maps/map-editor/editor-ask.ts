import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';

import { MapAsk } from '../../../shared/map-ask/map-ask';
import type { EditorQuestion } from './editor-selection';

/**
 * The editor's question in place, above what the panel shows: "Salvar as mudanças em <nome>?" while only the point's own
 * fields are unsaved, else what would be lost, with "Descartar mudanças" and "Continuar editando".
 */
@Component({
  selector: 'app-editor-ask',
  imports: [MapAsk, MatButtonModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (question(); as question) {
      @for (q of [question]; track q.serial) {
        <div class="mr-panel">
          <app-map-ask
            [title]="q.title"
            cancelLabel="Continuar editando"
            [confirmLabel]="q.canSave ? 'Salvar e continuar' : 'Descartar mudanças'"
            (cancel)="keep.emit()"
            (confirm)="q.canSave ? save.emit() : discard.emit()"
          >
            @if (q.canSave) {
              <button extra matButton type="button" class="ask__discard" (click)="discard.emit()">
                Descartar mudanças
              </button>
            } @else {
              <p class="ask__lost">{{ q.lost }}</p>
            }
          </app-map-ask>
        </div>
      }
    }
  `,
  styles: `
    // Nothing of its own while no question waits, so the panel's column keeps its spacing.
    :host {
      display: contents;
    }

    .ask__discard {
      align-self: flex-start;
      color: var(--mr-danger-ink);
    }

    .ask__lost {
      margin: 0;
    }
  `,
})
export class EditorAsk {
  readonly question = input.required<EditorQuestion | null>();
  readonly keep = output<void>();
  readonly save = output<void>();
  readonly discard = output<void>();
}
