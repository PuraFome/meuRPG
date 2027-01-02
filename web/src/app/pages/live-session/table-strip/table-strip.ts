import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';

import { EncounterStatus } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatState } from '../../../core/combat/combat-state';
import { vitalsPool } from '../../../core/combat/form-pool';
import { hitSentence } from '../../../core/combat/own-hit';
import { tableStrip } from '../../../core/combat/table-strip';
import { TurnAlert } from '../../../core/combat/turn-alert';
import type { tableWaits } from '../../../core/combat/waiting-question';
import { WaitingStrip } from '../../../shared/waiting-strip/waiting-strip';
import type { LiveSessionState } from '../live-session-state';

/**
 * The strip over "Conversa" and "Ficha" on a phone: what waits on the table, or a hit on the player's character. Drawn
 * only while `open`, and empty for the master. The host takes no room of its own, so the strip sits in its parent.
 */
@Component({
  selector: 'app-table-strip',
  imports: [WaitingStrip],
  template: `
    @if (open()) {
      <app-waiting-strip
        [question]="view()"
        [tone]="view()?.tone ?? 'warning'"
        [go]="view()?.go ?? null"
        [shaking]="turnAlert.shaking()"
        [still]="turnAlert.highlighted()"
        (pressed)="go.emit(waits() === 'question')"
      />
    }
  `,
  styles: ':host { display: contents; row-gap: inherit; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TableStrip {
  readonly open = input.required<boolean>();
  readonly state = input.required<LiveSessionState>();
  readonly combat = input.required<CombatState>();
  readonly waits = input.required<ReturnType<typeof tableWaits>>();
  /** "Jogar" (`false`) or "Responder" (`true`) was pressed. */
  readonly go = output<boolean>();
  protected readonly turnAlert = inject(TurnAlert);

  protected readonly view = computed(() => {
    const hurt = this.combat().hurt();
    const own = this.state().ownVitals();
    const e = this.combat().encounter();
    if (this.state().isMaster() || !own || e?.status !== EncounterStatus.ACTIVE) {
      return null;
    }
    const hit = hurt ? hitSentence(hurt, own.hitPointsTemporary) : null;
    const pv = vitalsPool(own);
    return tableStrip(e, this.waits(), this.combat().asked(), hit, pv);
  });
}
