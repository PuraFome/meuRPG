// The last line of an opened row in the master's order: "Chamar a atenção" and the correction of the initiative (#1668).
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

import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { isPlayer } from '../../../../core/combat/combat-view';
import { focusWithRing } from '../../../../core/creatures/focus-ring';
import { ofOne } from '../../../../core/combat/initiative-fix';
import { NudgeButton } from '../../nudge-button/nudge-button';

/**
 * A line of its own under the row's three buttons: the bell of a player's row at the left and, where the server says the
 * initiative may be corrected, "Corrigir iniciativa" at the right, or "Mudar a correção" and "Desistir da correção" while one
 * waits. With neither it draws nothing.
 */
@Component({
  selector: 'app-row-foot',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule, NudgeButton],
  template: `
    @if (bell() || c().canCorrectInitiative) {
      <div class="foot">
        @if (bell()) {
          <app-nudge-button
            [campaignId]="campaignId()"
            [characterId]="c().characterId"
            [name]="c().label"
            [compact]="true"
          />
        }
        @if (c().canCorrectInitiative) {
          @if (c().initiativeNext === undefined) {
            <button
              matButton
              type="button"
              class="foot__fix"
              [attr.aria-label]="'Corrigir iniciativa ' + of()"
              (click)="correct.emit()"
            >
              Corrigir iniciativa
            </button>
          } @else {
            <div class="foot__two">
              <button
                matButton="outlined"
                type="button"
                [attr.aria-label]="'Mudar a correção da iniciativa ' + of()"
                (click)="correct.emit()"
              >
                <mat-icon aria-hidden="true">edit</mat-icon>Mudar a correção
              </button>
              <button
                matButton="outlined"
                type="button"
                class="foot__drop"
                disabledInteractive
                [disabled]="busy()"
                [attr.aria-label]="'Desistir da correção da iniciativa ' + of()"
                (click)="drop()"
              >
                <mat-icon aria-hidden="true">undo</mat-icon>Desistir da correção
              </button>
            </div>
          }
        }
      </div>
    }
  `,
  styles: `
    @use '../initiative-by-master/stacked';

    :host:empty {
      display: none;
    }

    .foot {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 6px;
      min-height: 44px;
      margin-left: -40px;
    }

    .foot__fix {
      --mat-button-text-label-text-color: var(--mr-accent-text);
      margin-left: auto;
      margin-right: -12px;
      white-space: nowrap;
    }

    .foot__two {
      @include stacked.pair;
      flex: 1;
    }
  `,
})
export class RowFoot {
  readonly c = input.required<Combatant>();
  readonly campaignId = input('');
  readonly busy = input(false);
  /** "Corrigir iniciativa" and "Mudar a correção": the dialog. */
  readonly correct = output<void>();
  /** "Desistir da correção": no question, the turn did not change. */
  readonly takeBack = output<void>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private dropped = false;
  /** The take back was seen on its way. */
  private sent = false;

  constructor() {
    // Once the correction is gone, the focus that was on "Desistir da correção" goes to "Corrigir iniciativa"; a focus that
    // has gone elsewhere meanwhile is left there.
    afterRenderEffect(() => {
      const waits = this.c().initiativeNext !== undefined; // read first, so the effect follows it
      const busy = this.busy();
      if (!this.dropped) {
        return;
      }
      if (waits) {
        // Done with the correction still there: the take back was refused.
        if (busy) {
          this.sent = true;
        } else if (this.sent) {
          this.dropped = false;
        }
        return;
      }
      this.dropped = false;
      const on = document.activeElement;
      if (on === document.body || this.host.contains(on)) {
        focusWithRing(this.host.querySelector<HTMLElement>('.foot__fix'));
      }
    });
  }

  protected bell(): boolean {
    return !!this.campaignId() && isPlayer(this.c()) && !!this.c().characterId;
  }

  protected of(): string {
    return ofOne(this.c());
  }

  protected drop(): void {
    // `disabledInteractive` keeps the button focusable, so the click still arrives.
    if (!this.busy()) {
      this.dropped = true;
      this.sent = false;
      this.takeBack.emit();
    }
  }
}
