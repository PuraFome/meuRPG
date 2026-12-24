import { ChangeDetectionStrategy, Component, input } from '@angular/core';

import type { AdvantageSource, RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import { d20Count } from '../../../../core/combat/roll-mode';
import { SourceRows } from '../roll-mode/source-rows';

/** How one target of a spell attack is rolled. */
export interface RayMode {
  /** "Normal", "Vantagem" or "Desvantagem". */
  readonly word: string;
  /** The word is the server's suggestion, not the caster's pick. */
  readonly suggested: boolean;
  /** The mode the server suggests, whatever is picked: the circumstances are its reasons. */
  readonly suggestedWord: string;
  /** "1d20", "2d20", or "3 pares" for several rays of two dice. */
  readonly dice: string;
  readonly sources: readonly AdvantageSource[];
}

/** The d20 of `rays` rays in one mode (nm-05 state 12). */
export function diceText(mode: RollMode, rays: number): string {
  if (d20Count(mode) === 1) {
    return `${rays}d20`;
  }
  return rays > 1 ? `${rays} pares` : '2d20';
}

/** One target's "Como rolar o d20", to read only: the choice of the mode is the picker's, for the whole cast. */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'app-ray-mode',
  imports: [SourceRows],
  template: `
    <div class="head">
      <h3 class="title">Como rolar o d20</h3>
      <span class="said"><b>{{ mode().word }}</b>{{ mode().suggested ? ' sugerido' : '' }} · {{ mode().dice }}</span>
    </div>
    @if (mode().sources.length) {
      <app-source-rows [sources]="mode().sources" [label]="'Por que o app sugere ' + mode().suggestedWord" />
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: 8px;
      padding: 10px 12px;
      border: 1px solid var(--mr-line);
      border-radius: var(--mr-radius-sm);
    }
    .head {
      display: flex;
      justify-content: space-between;
      align-items: baseline;
      gap: 8px;
      flex-wrap: wrap;
    }
    .title {
      margin: 0;
      font-size: var(--mr-font-15);
    }
    .said {
      font-size: var(--mr-font-14);
    }
  `,
})
export class RayModeView {
  readonly mode = input.required<RayMode>();
}
