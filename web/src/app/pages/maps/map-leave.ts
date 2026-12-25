import { Injectable, inject, signal } from '@angular/core';

import {
  LeaveQuestion,
  type LeaveWords,
  typedIn,
} from '../../shared/leave-question/leave-question';
import { UnsavedForms } from '../../shared/leave-question/unsaved-forms';

/** What the map editor adds to the page's question: the open point's fields and the strokes still on their way. */
export interface EditorUnsaved {
  words(): LeaveWords | null;
  strokes(): boolean;
}

/**
 * The map page's one "Sair sem salvar?", which the editor uses too. It outlives a change of layout, so a question that is
 * open keeps waiting for its answer. The page provides it, and draws it with `app-leave-question`.
 */
@Injectable()
export class MapLeave {
  private readonly forms = inject(UnsavedForms);
  /** The editor, while there is one. */
  readonly editor = signal<EditorUnsaved | null>(null);
  readonly question = new LeaveQuestion(() => this.words(), {
    browser: true,
    alsoUnsaved: () => this.editor()?.strokes() ?? false,
  });

  private words(): LeaveWords | null {
    const editor = this.editor();
    if (editor) {
      return editor.words();
    }
    const where = this.forms.where();
    return where === null ? null : typedIn(where);
  }
}
