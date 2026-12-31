import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  effect,
  input,
  output,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { SheetNotice } from '../sheet-undone';

/** What a player's sheet says in place of its steps once the master took back its roll, or the turn. Nothing until then. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-undone-notice',
  imports: [MatIconModule],
  template: `@if (notice(); as n) {
    <div class="mr-notice mr-notice--neutral" role="status" data-testid="sheet-undone">
      <mat-icon aria-hidden="true">undo</mat-icon>
      <p><strong>{{ n.lead }}</strong> {{ n.rest }}</p>
    </div>
  }`,
})
export class UndoneNotice {
  readonly notice = input.required<SheetNotice | null>();
}

/** The one button of a sheet that says so, with the focus on it. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-undone-button',
  imports: [MatButtonModule],
  template: `@if (notice(); as n) {
    <button #button matButton="filled" type="button" [class]="look()" (click)="done.emit()">{{ n.left ? 'Fechar' : label() }}</button>
  }`,
  styles: `
    :host {
      display: contents;
    }

    button {
      --mat-button-filled-container-height: 48px;
      --mat-button-filled-focus-state-layer-opacity: 0;
      width: 100%;
    }
  `,
})
export class UndoneButton {
  readonly notice = input.required<SheetNotice | null>();
  readonly label = input.required<string>();
  /** The class of the sheet's own main button. */
  readonly look = input.required<string>();
  readonly done = output<void>();
  private readonly button = viewChild('button', { read: ElementRef<HTMLButtonElement> });

  constructor() {
    effect(() => this.button()?.nativeElement.focus());
  }
}

/** Both pieces, for a sheet's `imports`. */
export const UNDONE_PIECES = [UndoneNotice, UndoneButton] as const;
