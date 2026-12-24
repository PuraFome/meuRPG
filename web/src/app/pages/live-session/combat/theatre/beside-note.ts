import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** The sentence about who stands beside whom, with its pictogram. The live region is the parent's. */
@Component({
  selector: 'app-beside-note',
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (text()) {
      <p class="note"><mat-icon aria-hidden="true">join_inner</mat-icon><span>{{ text() }}</span></p>
    }
  `,
  styles: `
    :host {
      display: block;
    }

    // With no sentence it takes no room, so that a flex parent adds no gap for it.
    :host:empty {
      position: absolute;
    }

    .note {
      display: flex;
      align-items: flex-start;
      gap: 6px;
      margin: 0;
      font-size: var(--mr-font-15);
      line-height: 20px;
      font-weight: 700;

      mat-icon {
        flex: none;
        width: 18px;
        height: 18px;
        margin-top: 1px;
        font-size: var(--mr-font-18);
      }
    }
  `,
})
export class BesideNote {
  readonly text = input.required<string>();
}
