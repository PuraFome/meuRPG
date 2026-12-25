import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

/**
 * Over the moving view (the board and its image are hidden): the master is showing an image, and "Ver" opens it. Not a status
 * region: the page's own notice already says it.
 */
@Component({
  selector: 'app-image-news',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  template: `
    @if (on()) {
      <div class="mr-notice mr-notice--neutral news">
        <button type="button" class="news__open" (click)="see.emit()">
          <mat-icon aria-hidden="true">image</mat-icon>
          <span class="news__text">O mestre está mostrando uma imagem</span>&ngsp;<span class="news__go">Ver</span>
        </button>
      </div>
    }
  `,
  styleUrls: ['../conversation/unread-notice.scss'],
  styles: `
    .news {
      margin-bottom: var(--mr-space-3);
    }
  `,
})
export class ImageNews {
  readonly on = input(false);
  readonly see = output<void>();
}
