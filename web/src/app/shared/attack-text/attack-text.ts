import { ChangeDetectionStrategy, Component, computed, input, linkedSignal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { textSource } from '../../core/creatures/creature-format';

let panels = 0;

const LABELS = { srd: 'Texto do SRD', table: 'Texto da ficha', unknown: 'Texto do ataque' };

/** The text of an attack as the stat block writes it (#1637), under a tag that says whose it is: the SRD's (in English),
 * a table creature's, or only "Texto do ataque" when the key does not say. With `fold`, a button opens it in place. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-attack-text',
  imports: [MatButtonModule, MatIconModule],
  template: `
    @if (fold()) {
      <button
        matButton="outlined"
        type="button"
        class="atxt__btn"
        [attr.aria-expanded]="open()"
        [attr.aria-controls]="panelId"
        [attr.aria-label]="name() ? label() + ' de ' + name() : null"
        (click)="open.set(!open())"
      >
        <mat-icon aria-hidden="true">description</mat-icon>{{ label() }}
      </button>
    }
    <div class="atxt__panel" [id]="panelId" [hidden]="fold() && !open()">
      <span class="atxt__tag">{{ tag() }}</span>
      <p class="atxt__text" [attr.lang]="source() === 'srd' ? 'en' : null">{{ text() }}</p>
    </div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--mr-space-2);
      min-width: 0;
    }

    .atxt__btn {
      min-height: 44px;
    }

    @media (max-width: 599px) {
      .atxt__btn {
        min-height: 48px;
      }
    }

    .atxt__panel {
      display: flex;
      flex-direction: column;
      gap: 2px;
      font-size: var(--mr-font-14);
      color: var(--mr-ink-muted);
    }

    .atxt__panel[hidden] {
      display: none;
    }

    .atxt__tag {
      font-weight: 700;
    }

    .atxt__text {
      margin: 0;
      white-space: pre-line;
      overflow-wrap: anywhere;
    }
  `,
})
export class AttackText {
  readonly text = input.required<string>();
  /** The action's key ("monster:shadow#drain"): whose text it is. */
  readonly actionKey = input.required<string>();
  /** The attack's name, for the button's accessible name. */
  readonly name = input('');
  readonly fold = input(true);

  protected readonly panelId = `attack-text-${++panels}`;
  protected readonly source = computed(() => textSource(this.actionKey()));
  protected readonly label = computed(() => LABELS[this.source()]);
  protected readonly tag = computed(() =>
    this.source() === 'srd' ? 'Texto do SRD, em inglês' : this.label(),
  );
  /** Another text starts closed. */
  protected readonly open = linkedSignal({ source: this.text, computation: () => false });
}
