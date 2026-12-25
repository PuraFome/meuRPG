import { signal } from '@angular/core';

import type { LightReach } from '../../../shared/editor-overlay/editor-overlay';
import type {
  FormInPlace,
  FormList,
  FormScope,
} from '../../../shared/leave-question/unsaved-forms';
import type { MapSelection } from '../../../shared/map-view/map-view';
import type { EditorMode } from '../editor-bar/editor-bar';

/** What the question "save, discard or keep editing?" needs from the editor. */
export interface EditorSelectionHost {
  /** Goes to the mode the master asked for. */
  applyMode(mode: EditorMode): void;
  /** Throws away the open point panel's unsaved changes. */
  discardPanel(): void;
  /** Saves the open point; `true` when it is saved. */
  save(): Promise<boolean>;
  /** The small forms of `scope` that hold something typed. */
  forms(scope: FormScope): readonly FormInPlace[];
  /** Whether the small form is still on screen. */
  isOpen(form: FormInPlace): boolean;
}

/** The words of the question that waits. */
export interface EditorQuestion {
  readonly title: string;
  /** What is lost; empty when "Salvar e continuar" is offered. */
  readonly lost: string;
  /** Only the point's own fields are unsaved, so saving them keeps everything. */
  readonly canSave: boolean;
  /** Which question this is, so a new one is drawn again and takes the focus. */
  readonly serial: number;
}

/**
 * What is chosen on the map (a point or a token) and the question that guards it: while the panel holds something unsaved,
 * whatever would close it (another point, a new one, a token, "Pintar", leaving "Pintar") waits for an answer.
 * "Salvar e continuar" is offered only when the point's own fields are all that is unsaved.
 * A form that is only emptied leaves the question waiting: it goes on after a save, a discard, or when its subject is gone.
 */
export class EditorSelection {
  readonly selection = signal<MapSelection | null>(null);
  /** What the master asked for while the panel holds something unsaved. */
  readonly pending = signal<MapSelection | null>(null);
  /** The mode the master asked for in the same situation. */
  readonly pendingMode = signal<EditorMode | null>(null);
  /** A new point or token asked for in the same situation. */
  private readonly pendingAction = signal<(() => void) | null>(null);
  /** A control of a list asked for, which closes forms of that list. */
  private readonly pendingForm = signal<{ lists: readonly FormList[]; go: () => void } | null>(
    null,
  );
  /** The forms the waiting question was asked about. */
  private readonly asked = signal<readonly FormInPlace[]>([]);
  private readonly serial = signal(0);
  /** The point was saved while the question waited. */
  private readonly savedMeanwhile = signal(false);
  readonly dirty = signal(false);
  private readonly panelErrorState = signal<string | null>(null);
  private readonly justCreatedState = signal(false);
  /** What the open point panel could not do ("Salvar ponto", "Apagar"). */
  readonly panelError = this.panelErrorState.asReadonly();
  /** The chosen point was just made: its panel puts the focus on the name. */
  readonly justCreated = this.justCreatedState.asReadonly();
  readonly lightReach = signal<LightReach | null>(null);

  constructor(private readonly host: EditorSelectionHost) {}

  /** The point on the panel has unsaved fields. */
  dirtyBlocks(): boolean {
    return this.dirty() && this.selection()?.kind === 'point';
  }

  /** Something on the point's panel would be lost. */
  private pointBlocks(): boolean {
    return this.dirtyBlocks() || this.host.forms('point').length > 0;
  }

  /**
   * A question waits and what it was about was saved or closed: every form it named is gone from the screen, or the
   * point it asked about alone was saved.
   */
  settled(): boolean {
    const asked = this.asked();
    if (!this.waiting() || asked.some((form) => this.host.isOpen(form))) {
      return false;
    }
    if (this.pendingForm()) {
      // A form of the same lists typed in since would be closed too.
      return this.typedForms().length === 0;
    }
    const done = asked.length > 0 || this.savedMeanwhile();
    return done && !this.pointBlocks() && this.host.forms('grid').length === 0;
  }

  /** The point's own fields were saved. */
  saved(): void {
    if (this.waiting()) {
      this.savedMeanwhile.set(true);
    }
  }

  private waiting(): boolean {
    const mode = this.pendingMode() !== null || this.pendingForm() !== null;
    return mode || this.pending() !== null || this.pendingAction() !== null;
  }

  private typedForms(): FormInPlace[] {
    const all = [...this.host.forms('point'), ...this.host.forms('grid')];
    const lists = this.pendingForm()?.lists;
    return lists ? all.filter((form) => form.list && lists.includes(form.list)) : all;
  }

  question(pointName: string): EditorQuestion | null {
    if (!this.waiting()) {
      return null;
    }
    const serial = this.serial();
    const open = this.asked().filter((form) => this.host.isOpen(form));
    const forms = [...new Set([...open, ...this.typedForms()])];
    if (forms.length === 0) {
      return { title: `Salvar as mudanças em ${pointName}?`, lost: '', canSave: true, serial };
    }
    const named = forms.map((form) => `“${form.name()}”`).join(' e ');
    const fields =
      !this.pendingForm() && this.dirtyBlocks()
        ? ` As mudanças em ${pointName || 'neste ponto'} também não foram salvas.`
        : '';
    return {
      title: 'Descartar o que você escreveu?',
      lost: `O que você escreveu em ${named} ainda não foi salvo.${fields}`,
      canSave: false,
      serial,
    };
  }

  /** Starts a new question over the forms that hold something now; the caller says what waits. */
  private ask(): void {
    this.keepEditing();
    this.serial.update((n) => n + 1);
    this.asked.set(this.typedForms());
  }

  request(next: MapSelection | null): void {
    const current = this.selection();
    if (current?.kind === next?.kind && current?.id === next?.id) {
      return;
    }
    if (this.pointBlocks()) {
      this.ask();
      this.pending.set(next ?? { kind: 'point', id: '' });
      return;
    }
    this.move(next);
  }

  requestMode(mode: EditorMode): void {
    const blocked = mode === 'paint' ? this.pointBlocks() : this.host.forms('grid').length > 0;
    if (blocked) {
      this.ask();
      this.pendingMode.set(mode);
      return;
    }
    this.host.applyMode(mode);
  }

  /** Something that closes the point's panel by itself (a new point, a new token). */
  requestAction(action: () => void): void {
    if (this.pointBlocks()) {
      this.ask();
      this.pendingAction.set(action);
      return;
    }
    action();
  }

  /** A control of a list in the panel, over a half filled form of `lists`: only those forms are at stake. */
  requestForm(lists: readonly FormList[], go: () => void): void {
    this.ask();
    this.pendingForm.set({ lists, go });
    // Again, now that the lists narrow the forms at stake.
    this.asked.set(this.typedForms());
  }

  /** Sets or clears the panel's error. */
  setPanelError(message: string | null): void {
    this.panelErrorState.set(message);
  }

  /** Chooses the point just made, and the panel asks for its name. */
  created(pointId: string): void {
    this.panelErrorState.set(null);
    this.justCreatedState.set(true);
    this.selection.set({ kind: 'point', id: pointId });
  }

  /** The chosen point is gone: nothing is chosen and nothing is left unsaved. */
  removed(): void {
    this.dirty.set(false);
    if (this.waiting() && !this.pendingForm()) {
      // The question's subject is gone: the master goes on with what was asked.
      this.continue();
    } else {
      this.move(null);
    }
  }

  move(next: MapSelection | null): void {
    this.keepEditing();
    this.justCreatedState.set(false);
    this.panelErrorState.set(null);
    this.lightReach.set(null);
    this.selection.set(next && next.id !== '' ? next : null);
  }

  async saveAndContinue(): Promise<void> {
    if (await this.host.save()) {
      this.continue();
    }
  }

  discardAndContinue(): void {
    // A list's control drops its forms alone: what the point has unsaved stays.
    if (!this.pendingForm()) {
      this.host.discardPanel();
      this.dirty.set(false);
    }
    this.continue();
  }

  keepEditing(): void {
    this.pending.set(null);
    this.pendingMode.set(null);
    this.pendingAction.set(null);
    this.pendingForm.set(null);
    this.asked.set([]);
    this.savedMeanwhile.set(false);
  }

  /** Does what the master asked for when the question came; nothing when none waits. */
  continue(): void {
    const mode = this.pendingMode();
    const next = this.pending();
    const action = this.pendingAction();
    const form = this.pendingForm();
    this.keepEditing();
    if (form !== null) {
      form.go();
    } else if (mode !== null) {
      // "Pintar" and "Pontos" each close what the other mode had chosen.
      this.move(null);
      this.host.applyMode(mode);
    } else if (action !== null) {
      this.move(null);
      action();
    } else if (next !== null) {
      this.move(next);
    }
  }
}
