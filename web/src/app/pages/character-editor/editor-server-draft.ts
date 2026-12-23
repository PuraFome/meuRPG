import { type Signal, computed, effect, untracked } from '@angular/core';

import { isFullSheetKind } from '../../core/characters/characters.types';
import { missingSentence, pendingLabels } from '../../shared/choice-groups/choice-picks';
import type {
  AbilityTableVm,
  CharacterEditorSource,
  CharacterFormValue,
} from './character-editor.types';
import type { EditorCatalog } from './editor-catalog';
import { EDITOR_STEP_LABELS } from './editor-labels';
import type { EditorPicks } from './editor-picks';
import { type PageState, previewInputOf } from './editor-state';
import { choicesAfterAnswer, serverDraftNeeded } from './full-draft';
import { ServerHitPoints } from './hit-points-server';
import { ServerChoices } from './server-choices';

/** The server cannot derive a draft while the page has no lists to read it by. */
function pageNotReady(): Promise<never> {
  return Promise.reject(new Error('the page is not ready'));
}

/** What `EditorServerDraft` reads from the page. */
export interface ServerDraftHost {
  readonly source: Pick<CharacterEditorSource, 'previewCharacter' | 'previewChoices'>;
  readonly state: Signal<PageState>;
  readonly views: EditorCatalog;
  readonly picks: EditorPicks;
  readonly abilityTable: Signal<AbilityTableVm | null>;
  /** The full sheet the draft stands for now. */
  readonly build: () => CharacterFormValue;
  /** What the person entered, as text: the form and the raw picks. */
  readonly personInput: () => string;
  /** A read took a pick back: the page says the table's content changed. */
  readonly noteContentChanged: () => void;
  /** Runs a write of the server's answer: a page that was as loaded stays so (`EditorDraft.keepClean`). */
  readonly keepClean?: (write: () => void) => void;
}

/**
 * What the server says about the draft on screen: the hit points and the spell numbers (`PreviewCharacter`) while the
 * "Pontos de vida" box or the "Magias" step is on screen, and the choices (`PreviewChoices`) the "Escolhas" step shows
 * with what is still open. A plain class the editor builds in its injection context: it keeps the effects that ask
 * again when the draft changes and the pick the draft stores that no choice offers any more, with a note when the
 * read that takes it was asked for the input of the answer before it.
 */
export class EditorServerDraft {
  /** The hit points the server derives for the draft while the "Pontos de vida" box is on screen. */
  readonly hitPoints = new ServerHitPoints(() => {
    const s = this.host.state();
    return s.status === 'ready'
      ? this.host.source.previewCharacter(previewInputOf(s, this.host.build(), true))
      : pageNotReady();
  });
  /** The choices the server reads in the draft while the "Escolhas" step may be on screen. */
  readonly choices = new ServerChoices(
    () => {
      const s = this.host.state();
      return s.status === 'ready'
        ? this.host.source.previewChoices(previewInputOf(s, this.host.build(), false))
        : pageNotReady();
    },
    () => this.host.personInput(),
  );
  /** What the server said about the draft's feats (a prerequisite not met), by feat key. */
  readonly featIssues = computed(() => this.hitPoints.answer()?.featIssues ?? {});
  /** What the server says the effects add to the hit points of the draft; `null` while it has no answer (the box adds up by itself). */
  readonly hitPointsFromEffects = computed(
    () => this.hitPoints.answer()?.hitPointsFromEffects ?? null,
  );
  readonly choicesAnswer = this.choices.answer.asReadonly();
  readonly choiceGroups = computed(() => this.choicesAnswer()?.groups ?? []);
  /** The step exists only when the race or a class asks a choice (a human rogue 1 has none). */
  readonly choicesStep = computed(() => this.choiceGroups().length > 0);
  private readonly pending = computed(() => pendingLabels(this.choiceGroups()));
  /** The open choices that stop a player's sheet: the languages and tools only warn. */
  private readonly blocking = computed(() => pendingLabels(this.choiceGroups(), false));
  /** The tab carries the "!" while a choice is open. */
  readonly pendingSteps = computed(() =>
    this.choicesStep() && this.pending().length > 0 ? [EDITOR_STEP_LABELS.escolhas] : [],
  );
  /** The steps built from the start: the ones whose content the save depends on. */
  readonly eagerSteps = computed(() => [
    ...(this.host.abilityTable() ? [EDITOR_STEP_LABELS.atributos] : []),
    ...(this.choicesStep() ? [EDITOR_STEP_LABELS.escolhas] : []),
  ]);
  /** A player's sheet cannot be saved with a choice open (the server refuses it); the master's NPCs and edits can. */
  readonly choicesBlocked = computed(() => {
    const s = this.host.state();
    return (
      s.status === 'ready' &&
      s.kind === 'player' &&
      !s.catalog.viewerIsMaster &&
      this.blocking().length > 0
    );
  });
  /** "Falta uma escolha: Estilo de Luta.", the description of the blocked button. */
  readonly missingText = computed(() => missingSentence(this.choiceGroups()));

  constructor(private readonly host: ServerDraftHost) {
    // While the "Pontos de vida" box or the "Magias" step is on screen, the server derives the draft (a race and a
    // class at least): the box adds up what the effects give, and the spell pickers count against the class's numbers.
    effect(() => {
      const { views, picks, state } = this.host;
      const boxOn = serverDraftNeeded({
        ready: state().status === 'ready',
        rolledBox:
          views.selectedHitPointsMethod() === 'rolled' &&
          views.rollsNeeded() > 0 &&
          views.hitDie() > 0,
        caster: views.isCaster(),
        feats: views.master() && picks.featKeys().length > 0,
      });
      if (!boxOn) {
        untracked(() => this.hitPoints.stop());
        return;
      }
      const ready = this.draftReady();
      untracked(() => this.hitPoints.draftChanged(ready));
    });
    // The server reads the draft for its choices (a race and a class at least) and the "Escolhas" step shows them.
    effect(() => {
      const s = this.host.state();
      if (s.status !== 'ready' || !isFullSheetKind(s.kind)) {
        untracked(() => this.choices.stop());
        return;
      }
      const ready = this.draftReady();
      untracked(() => this.choices.draftChanged(ready));
    });
    // A pick the draft stores that no choice offers any more goes, with its texts; the page says so when the person
    // had changed nothing since the previous answer.
    effect(() => {
      const answer = this.choicesAnswer();
      if (!answer) {
        return;
      }
      const { featureChoiceKeys, featureChoiceText } = this.host.picks;
      untracked(() => {
        const next = choicesAfterAnswer(answer, featureChoiceKeys(), featureChoiceText());
        this.host.keepClean?.(() => {
          if (next.keys) {
            featureChoiceKeys.set(next.keys);
          }
          if (next.texts) {
            featureChoiceText.set(next.texts);
          }
        });
        // A pick taken back by a read asked for the input of the answer before it: the table changed under it.
        if ((next.keys || next.texts) && this.choices.sameInput) {
          this.host.noteContentChanged();
        }
      });
    });
  }

  /** The page is gone: nothing more is asked, and no late answer lands. */
  stop(): void {
    this.choices.stop();
    this.hitPoints.stop();
  }

  /** The draft has what the server needs to read it (a race and a class at least). Reading the draft here makes
   * every signal it is built from a reason to ask again. */
  private draftReady(): boolean {
    const { views } = this.host;
    views.formChanges();
    const ready = views.selectedRaceKey() !== '' && views.selectedClassKey() !== '';
    if (ready) {
      this.host.build();
    }
    return ready;
  }
}
