import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { LogLine } from '../../../../core/combat/combat-log';

/**
 * What an area did to the master's creatures when the turn changed, on the master's page: the log's own sentences, until
 * touched or the next change of turn. The region is on the page before a notice arrives, so a screen reader says it, and
 * out of the flow until then, so the fixed bar and the rail give it no gap.
 */
@Component({
  selector: 'app-area-turn-notice',
  imports: [MatButtonModule, MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.silent]': '!lines().length' },
  template: `
    <div role="status" aria-live="polite">
      @if (lines().length) {
        <div class="mr-notice mr-notice--warning" data-testid="area-notice">
          <mat-icon aria-hidden="true">texture</mat-icon>
          <div>
            @for (l of lines(); track l.id) {
              <p>{{ l.text }}.</p>
            }
          </div>
          <button matButton type="button" (click)="dismiss.emit()">Entendi</button>
        </div>
      }
    </div>
  `,
  styles: `
    :host {
      display: block;
    }

    :host.silent {
      position: absolute;
    }

    p {
      margin: 0;
    }
  `,
})
export class AreaTurnNotice {
  readonly lines = input.required<readonly LogLine[]>();
  readonly dismiss = output<void>();
}

/**
 * After "Entendi": the focus goes to the first enabled control of the open tab that is in view (in the conversation, the
 * message box), else to the tab's panel. Nothing scrolls and no tab changes.
 */
export function focusOpenTab(root: HTMLElement): void {
  const panel = root.querySelector<HTMLElement>(
    '.phone__panel:not([hidden]), .tri__rail .rail__panel:not([hidden])',
  );
  if (!panel) {
    return;
  }
  const controls = panel.matches('.tri__chat')
    ? 'textarea'
    : 'button, a[href], input, textarea, [tabindex="0"]';
  const stop = [...panel.querySelectorAll<HTMLElement>(controls)].find(
    (el) => !el.matches(':disabled, [aria-disabled="true"]') && inView(el),
  );
  if (!stop) {
    panel.tabIndex = -1;
  }
  (stop ?? panel).focus({ preventScroll: true });
}

/** Whether the middle of the element is what the screen shows there: not scrolled away, hidden or covered. */
function inView(el: HTMLElement): boolean {
  const box = el.getBoundingClientRect();
  const shown = document.elementFromPoint?.(box.x + box.width / 2, box.y + box.height / 2);
  return !!shown && el.contains(shown);
}
