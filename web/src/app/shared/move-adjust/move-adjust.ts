import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/**
 * "Ajustar a escolha" (E9-05): four arrows, 44 px each, that move the chosen
 * square one over. A square is 30 px on a phone, too small to hit with a thumb
 * every time, so the arrows finish what the tap started (the map also takes
 * the arrow keys). While `disabled` the arrows answer nothing and say so, but
 * stay focusable: a move on its way must not drop the focus.
 */
let nextId = 0;

@Component({
  selector: 'app-move-adjust',
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="adj" role="group" [attr.aria-labelledby]="captionId">
      <span class="adj__cap" [id]="captionId">Ajustar a escolha</span>
      <span class="adj__btns">
        @for (a of arrows; track a.key) {
          <button
            type="button"
            class="adj__btn"
            [attr.aria-label]="a.label"
            [attr.aria-disabled]="disabled() ? 'true' : null"
            (click)="press(a.key)"
          >
            <mat-icon aria-hidden="true">{{ a.icon }}</mat-icon>
          </button>
        }
      </span>
    </div>
  `,
  styleUrl: './move-adjust.scss',
})
export class MoveAdjust {
  readonly disabled = input(false);
  /** The arrow key that stands for the button pressed. */
  readonly nudge = output<'ArrowLeft' | 'ArrowUp' | 'ArrowDown' | 'ArrowRight'>();
  protected readonly arrows = [
    { key: 'ArrowLeft', label: 'Um quadrado para a esquerda', icon: 'arrow_back' },
    { key: 'ArrowUp', label: 'Um quadrado para cima', icon: 'arrow_upward' },
    { key: 'ArrowDown', label: 'Um quadrado para baixo', icon: 'arrow_downward' },
    { key: 'ArrowRight', label: 'Um quadrado para a direita', icon: 'arrow_forward' },
  ] as const;
  protected readonly captionId = `move-adjust-${nextId++}`;

  protected press(key: 'ArrowLeft' | 'ArrowUp' | 'ArrowDown' | 'ArrowRight'): void {
    if (!this.disabled()) {
      this.nudge.emit(key);
    }
  }
}
