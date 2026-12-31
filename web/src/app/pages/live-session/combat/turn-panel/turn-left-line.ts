import { ChangeDetectionStrategy, Component, input } from '@angular/core';

import type { TurnLeftLine } from '../../../../core/combat/turn-left';

/** "O mestre devolveu a vez para Brisa. A sua vem em seguida.", on the turn's card; nothing while there is none. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-turn-left-line',
  template: `@if (line(); as l) {
    <p class="turn__next" role="status">{{ l.lead }} {{ l.rest }}</p>
  }`,
  styles: `
    :host {
      display: contents;
    }

    .turn__next {
      margin: 0;
      font-size: var(--mr-font-16);
      line-height: 22px;
    }
  `,
})
export class TurnLeftSentence {
  readonly line = input.required<TurnLeftLine | null>();
}
