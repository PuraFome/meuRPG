import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** The line under an NPC's list in a combat without a map: the master says who is in reach. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-cast-no-map-note',
  imports: [MatIconModule],
  template: `@if (on()) {
    <mat-icon aria-hidden="true">location_off</mat-icon>
    <span><b>Você decide quem está ao alcance.</b> Sem mapa, o app não mostra distância.</span>
  }`,
  host: { '[style.display]': "on() ? null : 'none'" },
  styles: `
    :host {
      display: flex;
      gap: 8px;
      font-size: var(--mr-font-14);
      line-height: 19px;
    }

    .mat-icon {
      width: 16px;
      height: 16px;
      flex-shrink: 0;
      font-size: 16px;
    }
  `,
})
export class CastNoMapNote {
  readonly on = input(false);
}
