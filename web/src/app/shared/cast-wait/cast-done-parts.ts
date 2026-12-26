import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** A step of the choosing that is done: what it was and what was chosen. `names` are written in bold, with "e" before the last. */
export interface DonePart {
  readonly cap: string;
  readonly line?: string;
  readonly names?: readonly string[];
}

/** What was chosen, as done steps, while the cast waits: the look of the attack sheet's parts. */
@Component({
  selector: 'app-cast-done-parts',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    @for (p of parts(); track p.cap) {
      <div class="part">
        <mat-icon class="part__check" aria-hidden="true">check</mat-icon>
        <p class="part__body">
          <span class="part__cap">{{ p.cap }}</span>
          <span class="part__line">
            @if (p.names; as names) {
              @for (n of names; track $index) {
                {{ $first ? '' : $last ? ' e ' : ', ' }}<b>{{ n }}</b>
              }
            } @else {
              {{ p.line }}
            }
          </span>
        </p>
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: 14px;
    }

    :host:empty {
      display: none;
    }

    .part {
      display: flex;
      align-items: flex-start;
      gap: 12px;
    }

    .part__check {
      flex: none;
      box-sizing: border-box;
      width: 24px;
      height: 24px;
      padding: 4px;
      border-radius: 50%;
      background: var(--mr-ink);
      color: var(--mr-surface);
      font-size: var(--mr-font-16);
    }

    .part__body {
      display: flex;
      flex-direction: column;
      min-width: 0;
      margin: 0;
    }

    .part__cap {
      font-size: var(--mr-font-13);
      line-height: 24px;
      color: var(--mr-ink-muted);
    }

    .part__line {
      font-size: var(--mr-font-17);
      line-height: 22px;
    }
  `,
})
export class CastDoneParts {
  readonly parts = input.required<readonly DonePart[]>();
}
