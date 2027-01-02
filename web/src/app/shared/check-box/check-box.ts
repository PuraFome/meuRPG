import { Component, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/**
 * The app's checkbox for a list of choices (who joins the combat, who gets
 * the XP): a 24px box in a 44px target, with a real `<input type="checkbox">`
 * underneath and the box drawn over it. `label` is what a screen reader
 * hears ("Incluir Pensantus"); the person's name next to it is the row's
 * own text. The parent owns the state: `toggle` says the person tapped.
 */
@Component({
  selector: 'app-check-box',
  imports: [MatIconModule],
  template: `
    <label class="check" [class.check--text]="text()">
      <input
        type="checkbox"
        class="box"
        [checked]="checked()"
        [disabled]="disabled()"
        (change)="toggle.emit()"
      />
      <span class="mark" aria-hidden="true"><mat-icon>check</mat-icon></span>
      @if (text()) {
        <span aria-hidden="true">{{ text() }}</span>
      }
      <span class="mr-visually-hidden">{{ label() }}</span>
    </label>
  `,
  styles: `
    :host {
      display: inline-flex;
    }

    .check {
      position: relative;
      display: flex;
      align-items: center;
      justify-content: center;
      width: 24px;
      height: 24px;
    }

    // With a word beside the box the label holds both, so a tap on the word ticks it.
    .check--text {
      justify-content: flex-start;
      gap: 12px;
      width: auto;
    }

    .box {
      position: absolute;
      inset: -10px;
      margin: 0;
      opacity: 0;
      cursor: pointer;
    }

    .mark {
      display: flex;
      align-items: center;
      justify-content: center;
      box-sizing: border-box;
      width: 24px;
      height: 24px;
      border: 2px solid var(--mr-control-line);
      border-radius: 5px;
      color: transparent;
      pointer-events: none;

      .mat-icon {
        width: 18px;
        height: 18px;
        font-size: var(--mr-font-18);
      }
    }

    .box:checked + .mark {
      border-color: var(--mr-accent);
      background: var(--mr-accent);
      color: var(--mr-on-accent);
    }

    .box:focus-visible + .mark {
      outline: 2px solid var(--mr-focus);
      outline-offset: 2px;
    }
  `,
})
export class CheckBox {
  readonly checked = input(false);
  readonly disabled = input(false);
  /** What a screen reader hears for the box. */
  readonly label = input.required<string>();
  /** A visible word beside the box, part of its target. */
  readonly text = input('');

  readonly toggle = output<void>();
}
