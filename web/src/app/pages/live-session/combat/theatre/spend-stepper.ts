import { Component, computed, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { SpendView } from '../../../../core/combat/theatre-jump';

let nextId = 0;

/**
 * The amount of "Gastar movimento" (RN-25, E10-04): a minus, the amount in meters with one decimal and a plus. The steps and the stops
 * are the caller's (`spendView`): 1,5 m walked, crawled or jumped far, 0,3 m jumped up. The button at a stop goes dashed. Both the
 * master's row and the player's sheet use it, with the amount held by the caller so a refresh of the combat never changes what was
 * chosen, only the limits.
 */
@Component({
  selector: 'app-spend-stepper',
  imports: [MatIconModule],
  template: `
    <div class="stepper" role="group" [attr.aria-label]="label()" [attr.aria-describedby]="describedBy() || null">
      <button type="button" class="step" [attr.aria-label]="lessLabel()" [attr.aria-disabled]="!view().canLess || busy()" (click)="move(-1)">
        <mat-icon aria-hidden="true">remove</mat-icon>
      </button>
      <output class="amount" [id]="id" aria-live="polite" [attr.aria-label]="name() + ': ' + view().text">{{ view().text }}</output>
      <button type="button" class="step" [attr.aria-label]="moreLabel()" [attr.aria-disabled]="!view().canMore || busy()" (click)="move(1)">
        <mat-icon aria-hidden="true">add</mat-icon>
      </button>
    </div>
  `,
  host: { '[class.fill]': 'fill()' },
  styles: `
    :host {
      display: inline-block;
    }

    :host(.fill) {
      display: block;
      flex: 1 0 100%;
    }

    :host(.fill) .amount {
      flex: 1;
    }

    .stepper {
      display: flex;
      align-items: center;
      gap: 12px;
    }

    .step {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      box-sizing: border-box;
      width: 44px;
      height: 44px;
      padding: 0;
      border: 1px solid var(--mr-control-line);
      border-radius: var(--mr-radius-sm);
      background: var(--mr-surface);
      color: var(--mr-ink);
      cursor: pointer;
    }

    // At its limit: dashed and quiet, still focusable (the reason is the line the caller writes near it).
    .step[aria-disabled='true'] {
      border-style: dashed;
      color: var(--mr-ink-muted);
      cursor: default;
    }

    .step:focus-visible {
      outline: 2px solid var(--mr-focus);
      outline-offset: 2px;
    }

    .amount {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      box-sizing: border-box;
      min-width: 84px;
      height: 44px;
      padding: 0 12px;
      border: 1px solid var(--mr-control-line);
      border-radius: var(--mr-radius-sm);
      font-size: var(--mr-font-20);
      font-weight: 700;
      font-variant-numeric: tabular-nums;
    }
  `,
})
export class SpendStepper {
  /** The number and its stops, from `spendView`. */
  readonly view = input.required<SpendView>();
  readonly label = input('Quanto gastar');
  /** The line that says what the number is, for the group's description. */
  readonly describedBy = input('');
  readonly busy = input(false);
  /** The stepper takes the whole line: the minus, the number and the plus spread to the width of the button under it. */
  readonly fill = input(false);
  readonly step = output<-1 | 1>();

  protected readonly id = `spend-amount-${nextId++}`;
  private readonly high = computed(() => this.view().jumping && this.view().kind === 'high');
  protected readonly lessLabel = computed(() =>
    this.high() ? 'Diminuir a altura em 0,3 m' : 'Menos 1,5 m',
  );
  protected readonly moreLabel = computed(() =>
    this.high() ? 'Aumentar a altura em 0,3 m' : 'Mais 1,5 m',
  );
  /** What the number is, as the screen reader says it with the number. */
  protected readonly name = computed(() => {
    if (!this.view().jumping) {
      return 'Quanto gastar';
    }
    return this.high() ? 'Altura do salto' : 'Distância do salto';
  });

  protected move(direction: -1 | 1): void {
    // At its limit the button stays focusable (aria-disabled), and a press does nothing.
    if (this.busy() || (direction === -1 ? !this.view().canLess : !this.view().canMore)) {
      return;
    }
    this.step.emit(direction);
  }
}
