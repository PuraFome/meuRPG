import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { ZoneView } from '../../../../core/combat/zones';

/**
 * The chips of a zone's card: the time left, the concentration and who stands inside. A reader with hidden details
 * still reads who is inside; the numbers are not theirs.
 */
@Component({
  selector: 'app-zone-chips',
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './zone-chips.html',
  styleUrl: './zone-chips.scss',
})
export class ZoneChips {
  readonly zone = input.required<ZoneView>();
}
