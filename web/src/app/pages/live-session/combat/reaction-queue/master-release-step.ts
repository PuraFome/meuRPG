import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  effect,
  inject,
  input,
  output,
  untracked,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { ReadiedReleaseView } from '../readied-window-sheet/readied-release-view';
import { ReadiedRollStep } from '../readied-window-sheet/readied-roll-step';
import type { MasterRelease } from './master-release';

/**
 * The master's step inside the row of a readied window (#938, boards 938-05 and 938-06): the dice, then what they rolled with the
 * damage of a hit, or the sentence of a window that went away. No dialog, and no filled button.
 */
@Component({
  selector: 'app-master-release-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule, ReadiedReleaseView, ReadiedRollStep],
  templateUrl: './master-release-step.html',
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--mr-space-3);
      padding-top: 8px;
      border-top: 1px solid var(--mr-warning-line);
    }

    p {
      margin: 0;
    }

    .close {
      --mat-button-outlined-container-height: 48px;
      align-self: stretch;
    }
  `,
})
export class MasterReleaseStep {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  readonly release = input.required<MasterRelease>();
  /** "Voltar": nothing was sent. */
  readonly back = output<void>();
  /** "Fechar": the step leaves the queue. */
  readonly closed = output<void>();

  constructor() {
    // A hit waiting for a reaction, or a damage that went away, follows the combat.
    effect(() => {
      const release = this.release();
      const result = release.result();
      release.combat();
      if (result) {
        untracked(() => void result.follow());
      }
    });
  }

  protected answer(how: 'app' | readonly number[]): void {
    void this.release().answer(how, this.host.nativeElement);
  }

  protected answerRays(rays: readonly (readonly number[])[]): void {
    void this.release().answerRays(rays, this.host.nativeElement);
  }
}
