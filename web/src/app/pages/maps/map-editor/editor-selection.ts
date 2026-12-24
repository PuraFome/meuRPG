import { signal } from '@angular/core';

import type { LightReach } from '../../../shared/editor-overlay/editor-overlay';
import type { FormScope } from '../../../shared/leave-question/unsaved-forms';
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
  /** The names of the small forms of `scope` that hold something typed. */
  forms(scope: FormScope): readonly string[];
}

/** The words of the question that waits. */
export interface EditorQuestion {
  readonly title: string;
  /** What is lost; empty when "Salvar e continuar" is offered. */
  readonly lost: string;
  /** Only the point's own fields are unsaved, so saving them keeps everything. */
  readonly canSave: boolean;
}

/**
 * What is chosen on the map (a point or a token) and the question that guards it: while the panel holds something unsaved,
 * whatever would close it (another point, a new one, a token, "Pintar", leaving "Pintar") waits for an answer.
 * "Salvar e continuar" is offered only when the point's own fields are all that is unsaved.
 */
export class EditorSelection {
  readonly selection = signal<MapSelection | null>(null);
  /** What the master asked for while the panel holds something unsaved. */
  readonly pending = signal<MapSelection | null>(null);
  /** The mode the master asked for in the same situation. */
  readonly pendingMode = signal<EditorMode | null>(null);
  /** A new point or token asked for in the same situation. */
  private readonly pendingAction = signal<(() => void) | null>(null);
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

  /** A question waits and nothing it was about is unsaved any more. */
  settled(): boolean {
    return this.waiting() && !this.pointBlocks() && this.host.forms('grid').length === 0;
  }

  private waiting(): boolean {
    return this.pending() !== null || this.pendingMode() !== null || this.pendingAction() !== null;
  }

  question(pointName: string): EditorQuestion | null {
    if (!this.waiting()) {
      return null;
    }
    const forms = [...this.host.forms('point'), ...this.host.forms('grid')];
    if (forms.length === 0) {
      return { title: `Salvar as mudanças em ${pointName}?`, lost: '', canSave: true };
    }
    const named = forms.map((name) => `“${name}”`).join(' e ');
    const fields = this.dirtyBlocks()
      ? ` As mudanças em ${pointName || 'neste ponto'} também não foram salvas.`
      : '';
    return {
      title: 'Descartar o que você escreveu?',
      lost: `O que você escreveu em ${named} ainda não foi salvo.${fields}`,
      canSave: false,
    };
  }

  request(next: MapSelection | null): void {
    const current = this.selection();
    if (current?.kind === next?.kind && current?.id === next?.id) {
      return;
    }
    if (this.pointBlocks()) {
      this.keepEditing();
      this.pending.set(next ?? { kind: 'point', id: '' });
      return;
    }
    this.move(next);
  }

  requestMode(mode: EditorMode): void {
    const blocked = mode === 'paint' ? this.pointBlocks() : this.host.forms('grid').length > 0;
    if (blocked) {
      this.keepEditing();
      this.pendingMode.set(mode);
      return;
    }
    this.host.applyMode(mode);
  }

  /** Something that closes the point's panel by itself (a new point, a new token). */
  requestAction(action: () => void): void {
    if (this.pointBlocks()) {
      this.keepEditing();
      this.pendingAction.set(action);
      return;
    }
    action();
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
    if (this.waiting()) {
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
    this.host.discardPanel();
    this.dirty.set(false);
    this.continue();
  }

  keepEditing(): void {
    this.pending.set(null);
    this.pendingMode.set(null);
    this.pendingAction.set(null);
  }

  /** Does what the master asked for when the question came; nothing when none waits. */
  continue(): void {
    const mode = this.pendingMode();
    const next = this.pending();
    const action = this.pendingAction();
    this.keepEditing();
    if (mode !== null) {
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
