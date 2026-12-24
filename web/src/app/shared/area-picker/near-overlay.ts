import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** The squares near the sphere where it would stand: the veil and dashed edge of the map's zones, with no pattern. It only
 * draws; it takes no pointer. */
@Component({
  selector: 'app-near-overlay',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <svg aria-hidden="true" preserveAspectRatio="none" [attr.viewBox]="'0 0 ' + columns() + ' ' + rows()">
      <path class="no__fill" [attr.d]="fill()" />
      <path class="no__halo" [attr.d]="edge()" />
      <path class="no__edge" [attr.d]="edge()" />
    </svg>
  `,
  styles: `
    :host {
      position: absolute;
      inset: 0;
      pointer-events: none;
    }

    svg {
      position: absolute;
      inset: 0;
      // Under the frame of the picked square, whose label would read through the veil.
      z-index: 1;
      display: block;
      width: 100%;
      height: 100%;
    }

    path {
      vector-effect: non-scaling-stroke;
    }

    .no__fill {
      fill: color-mix(in srgb, var(--mr-map-token-surface) 38%, transparent);
    }

    .no__halo,
    .no__edge {
      fill: none;
      stroke-linecap: square;
    }

    .no__halo {
      stroke: var(--mr-map-token-surface);
      stroke-width: 5;
    }

    .no__edge {
      stroke: var(--mr-map-accent);
      stroke-width: 2.5;
      stroke-dasharray: 6 4;
    }
  `,
})
export class NearOverlay {
  readonly columns = input.required<number>();
  readonly rows = input.required<number>();
  readonly fill = input.required<string>();
  readonly edge = input.required<string>();
}
