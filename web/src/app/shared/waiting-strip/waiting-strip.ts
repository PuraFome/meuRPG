import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterRenderEffect,
  inject,
  input,
  output,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { RouterLink } from '@angular/router';

import type { WaitingQuestion } from '../../core/combat/waiting-question';

/**
 * The question of the fight that waits, pinned under the app bar over the sheet, with "Responder" to the live session.
 * The host is the live region and is empty when nothing waits. It takes room, and the line a scrolled player was reading
 * stays in its place: the browser's scroll anchoring does it, and where there is none the component corrects the scroll.
 */
@Component({
  selector: 'app-waiting-strip',
  imports: [MatButtonModule, MatIconModule, RouterLink],
  template: `
    @if (question(); as q) {
      <div class="mr-notice ask" [class]="'mr-notice--' + tone()">
        <mat-icon aria-hidden="true">{{ q.icon }}</mat-icon>
        <p class="ask__text">
          <strong>{{ q.title }}<span class="ask__stop">.</span></strong>
          <span>{{ q.line }}</span>
        </p>
        @if (!campaignId() && go()) {
          <button matButton="outlined" type="button" class="ask__go" (click)="pressed.emit()">{{ go() }}</button>
        } @else if (go()) {
          <a matButton="outlined" class="ask__go" [routerLink]="['/campaigns', campaignId(), 'session']">{{ go() }}</a>
        }
      </div>
    }
  `,
  styleUrl: './waiting-strip.scss',
  host: { role: 'status', '[class.mr-nudge]': 'shaking()', '[class.mr-nudge--still]': 'still()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WaitingStrip {
  readonly question = input.required<WaitingQuestion | null>();
  /** The campaign whose session the button opens; empty on the session page itself, where it says `pressed`. */
  readonly campaignId = input('');
  readonly tone = input<'warning' | 'danger'>('warning');
  readonly go = input<string | null>('Responder');
  readonly shaking = input(false);
  readonly still = input(false);
  readonly pressed = output<void>();
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  /** The room the strip took after the last change, its gap included. */
  private taken = 0;

  constructor() {
    afterRenderEffect(() => {
      const shown = this.question() !== null;
      const el = this.host.nativeElement;
      const parent = el.parentElement;
      const gap = parent ? parseFloat(getComputedStyle(parent).rowGap) || 0 : 0;
      const taken = shown ? el.offsetHeight + gap : 0;
      const moved = taken - this.taken;
      this.taken = taken;
      const anchors = globalThis.CSS?.supports?.('overflow-anchor', 'auto') ?? false;
      if (moved !== 0 && !anchors && window.scrollY > 0) {
        window.scrollBy(0, moved);
      }
    });
  }
}
