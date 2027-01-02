import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';

import type { VitalsVm } from '../../../core/play/live-session.types';

/** "Percepção passiva" over the rows of "Grupo", the master's alone: everyone's number, from the highest. */
@Component({
  selector: 'app-party-passive',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatIconModule],
  templateUrl: './party-passive.html',
  styleUrl: './party-passive.scss',
})
export class PartyPassive {
  readonly party = input.required<readonly VitalsVm[]>();

  /** A copy that carries no number is left out. */
  protected readonly passives = computed(() =>
    this.party()
      .filter((v) => (v.passivePerception ?? 0) > 0)
      .sort((a, b) => (b.passivePerception ?? 0) - (a.passivePerception ?? 0)),
  );
}
