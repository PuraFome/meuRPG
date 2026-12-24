import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** "Ajustar o ponto, um quadrado por toque": four buttons that move the point of an area a square at a time. */
@Component({
  selector: 'app-area-nudge',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    @if (shown()) {
      <div class="nudge" role="group" [attr.aria-labelledby]="labelId()">
        <span class="nudge__cap" [id]="labelId()">Ajustar o ponto, um quadrado por toque</span>
        <div class="nudge__row">
          <button type="button" class="nudge__btn" aria-label="Um quadrado para a esquerda" (click)="step.emit({ col: -1, row: 0 })"><mat-icon aria-hidden="true">chevron_left</mat-icon></button>
          <button type="button" class="nudge__btn" aria-label="Um quadrado para cima" (click)="step.emit({ col: 0, row: -1 })"><mat-icon aria-hidden="true">arrow_upward</mat-icon></button>
          <button type="button" class="nudge__btn" aria-label="Um quadrado para baixo" (click)="step.emit({ col: 0, row: 1 })"><mat-icon aria-hidden="true">expand_more</mat-icon></button>
          <button type="button" class="nudge__btn" aria-label="Um quadrado para a direita" (click)="step.emit({ col: 1, row: 0 })"><mat-icon aria-hidden="true">chevron_right</mat-icon></button>
        </div>
      </div>
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    .nudge {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-2);
    }

    .nudge__cap {
      font-size: var(--mr-font-14);
      color: var(--mr-ink-muted);
    }

    .nudge__row {
      display: grid;
      grid-template-columns: repeat(4, minmax(0, 1fr));
      gap: var(--mr-space-2);
    }

    .nudge__btn {
      display: flex;
      align-items: center;
      justify-content: center;
      box-sizing: border-box;
      min-height: 44px;
      border: 1px solid var(--mr-control-line);
      border-radius: var(--mr-radius-sm);
      background: var(--mr-surface);
      color: var(--mr-ink);
      font: inherit;
      cursor: pointer;

      &:focus-visible {
        outline: 2px solid var(--mr-focus);
        outline-offset: 2px;
      }
    }
  `,
})
export class AreaNudge {
  readonly shown = input(false);
  /** The id of the caption, which names the group. */
  readonly labelId = input.required<string>();
  /** One square this way. */
  readonly step = output<{ col: number; row: number }>();
}
