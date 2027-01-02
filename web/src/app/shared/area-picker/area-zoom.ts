import { ChangeDetectionStrategy, Component, input, model } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** The zoom of a picker: step 0 fits the map to its box, `last` is the closest. Over the map's corner, or in a row under it (`below`). */
@Component({
  selector: 'app-area-zoom',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    <div class="zoom" [class.zoom--below]="below()" role="group" aria-label="Zoom do mapa">
      <button type="button" aria-label="Aproximar o mapa" [attr.aria-disabled]="zoom() === last() ? 'true' : null" (click)="by(1)">
        <mat-icon aria-hidden="true">zoom_in</mat-icon>
      </button>
      <button type="button" aria-label="Afastar o mapa" [attr.aria-disabled]="zoom() === 0 ? 'true' : null" (click)="by(-1)">
        <mat-icon aria-hidden="true">zoom_out</mat-icon>
      </button>
    </div>
  `,
  styles: `
    :host {
      display: contents;
    }

    // It stays at the corner of the visible map while it scrolls under it.
    .zoom {
      position: absolute;
      top: 8px;
      right: 8px;
      z-index: 8;
      display: flex;
      flex-direction: column;
      gap: 6px;

      &.zoom--below {
        position: static;
        flex-direction: row;
      }

      button {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 44px;
        height: 44px;
        padding: 0;
        border: 1px solid var(--mr-control-line);
        border-radius: var(--mr-radius-sm);
        background: var(--mr-surface);
        color: var(--mr-ink);
        cursor: pointer;
      }

      button[aria-disabled='true'] {
        border-style: dashed;
        color: var(--mr-ink-muted);
        cursor: default;
      }
    }
  `,
})
export class AreaZoom {
  readonly zoom = model.required<number>();
  readonly last = input.required<number>();
  readonly below = input(false);

  protected by(delta: 1 | -1): void {
    this.zoom.update((z) => Math.min(this.last(), Math.max(0, z + delta)));
  }
}
