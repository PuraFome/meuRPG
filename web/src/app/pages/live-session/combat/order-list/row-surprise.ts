import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import { MasterHides } from '../contest-master/master-hides';

/** The mark of a surprised combatant under its token in the folded order: the token's button says the word. */
@Component({
  selector: 'app-row-surprise',
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (shown()) {
      <mat-icon class="mark" aria-hidden="true">bolt</mat-icon>
    }
  `,
  styles: `
    .mark {
      width: 16px;
      height: 16px;
      margin-top: 4px;
      font-size: 16px;
      color: var(--mr-ink-muted);
    }
  `,
})
export class RowSurprise {
  readonly id = input.required<string>();
  private readonly hides = inject(MasterHides);
  protected readonly shown = computed(() => this.hides.isSurprised(this.id()));
}
