import { ChangeDetectionStrategy, Component } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/** "Escondido" beside the name of a hidden creature, which only the master reads. */
@Component({
  selector: 'app-hidden-tag',
  imports: [MatIconModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: '<mat-icon aria-hidden="true">visibility_off</mat-icon>Escondido',
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      margin-inline-start: 6px;
      padding: 0 6px;
      border: 1px dashed var(--mr-control-line);
      border-radius: var(--mr-radius-sm);
      vertical-align: 2px;
      font-family: var(--mr-font-sans);
      font-size: var(--mr-font-14);
      line-height: 18px;
      font-weight: 700;
    }

    mat-icon {
      flex: none;
      width: 16px;
      height: 16px;
      font-size: var(--mr-font-16);
    }
  `,
})
export class HiddenTag {}
