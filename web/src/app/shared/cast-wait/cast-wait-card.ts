import { ChangeDetectionStrategy, Component, input } from '@angular/core';

import type { CastWaitCard } from '../../core/combat/cast-wait';
import { MasterWait } from '../master-wait/master-wait';

/**
 * The card of a cast that waits (RN-31), "Esperando o mestre" and then "A resposta veio": one live region around both, on the
 * page before the text. A sheet keeps it in its template and hands it `null` while there is nothing to say.
 */
@Component({
  selector: 'app-cast-wait',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MasterWait],
  host: { class: 'mr-live', role: 'status' },
  template: `@if (card(); as c) {<app-master-wait [icon]="c.icon" [title]="c.title" [detail]="c.detail" [live]="false" />}`,
})
export class CastWaitRegion {
  readonly card = input.required<CastWaitCard | null>();
}
