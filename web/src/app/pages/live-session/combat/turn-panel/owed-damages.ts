import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import type { PendingDamage } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { OwedDamage } from '../../../../core/combat/owed-damage';
import { MasterWait } from '../../../../shared/master-wait/master-wait';

/**
 * "Falta rolar o dano", off the player's turn (#948, #1624): a hit of theirs or of a creature of theirs that nobody's turn
 * waits for, said in the turn card with the button that opens the sheet at it. Rolled on a character, it waits for the
 * master. The status region is in the card before anything arrives, so what arrives is read.
 */
@Component({
  selector: 'app-owed-damages',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MasterWait, MatButtonModule, MatIconModule],
  template: `
    <div class="mr-live owed" role="status" data-testid="owed-damages">
      @for (n of notices(); track n.damage.id) {
        @if (n.kind === 'wait') {
          <app-master-wait
            data-testid="owed-wait"
            [live]="false"
            [title]="'Esperando o mestre aplicar ' + n.amount + ' de dano'"
            [detail]="n.lines[0]"
          />
        } @else {
          <div class="mr-notice mr-notice--warning owed__notice" data-testid="owed-damage">
            <div class="mr-notice__said">
              <mat-icon aria-hidden="true">warning</mat-icon>
              <p class="owed__text">
                <strong>{{ n.kind === 'sum' ? 'Falta digitar de novo a soma do dano' : 'Falta rolar o dano' }}</strong>
                @for (line of n.lines; track $index) {
                  <span>{{ line }}</span>
                }
              </p>
            </div>
            <button
              matButton="outlined"
              type="button"
              disabledInteractive
              [disabled]="busy()"
              [attr.aria-label]="ariaLabel(n)"
              (click)="open(n)"
            >
              {{ verb(n) }}
            </button>
          </div>
        }
      }
    </div>
  `,
  styles: `
    :host {
      display: contents;
    }

    .owed {
      gap: 8px;
    }

    .owed__notice {
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
    }

    .owed__text {
      display: flex;
      flex-direction: column;
      min-width: 0;
      overflow-wrap: anywhere;
    }

    button {
      min-height: 44px;
    }
  `,
})
export class OwedDamages {
  readonly notices = input.required<readonly OwedDamage[]>();
  readonly busy = input(false);
  /** The damage to roll. */
  readonly roll = output<PendingDamage>();

  private readonly buttons = computed(() => this.notices().filter((n) => n.kind !== 'wait').length);

  protected verb(n: OwedDamage): string {
    return n.kind === 'sum' ? 'Digitar a soma' : 'Rolar o dano';
  }

  /** A creature's button says whose it is; the character's says what for, when there are several. */
  protected ariaLabel(n: OwedDamage): string | null {
    const about = n.creature || (this.buttons() > 1 ? n.name : '');
    return about ? `${this.verb(n)}: ${about}` : null;
  }

  protected open(n: OwedDamage): void {
    // `disabledInteractive` keeps the button focusable, so the click still arrives.
    if (!this.busy()) {
      this.roll.emit(n.damage);
    }
  }
}
