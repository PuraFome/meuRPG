import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  effect,
  inject,
  signal,
  untracked,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { Code, ConnectError } from '@connectrpc/connect';

import {
  type Combatant,
  type InitiativeCorrection,
  InitiativeCorrection_Change as Change,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatClient } from '../../../../core/combat/combat-client';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import type { CombatState } from '../../../../core/combat/combat-state';
import { initiativeFormula } from '../../../../core/combat/combat-view';
import { injectSheet } from '../../../../shared/sheet/sheet-host';
import { VitalsStepper } from '../../vitals-stepper/vitals-stepper';
import { CHECKING, correctionLine, correctionTitle } from './correction-line';

export interface CorrectInitiativeData {
  readonly campaignId: string;
  readonly encounterId: string;
  readonly combatant: Combatant;
  readonly state: CombatState;
}

/** The pause after the last number typed, before the server is asked. */
export const ASK_PAUSE_MS = 300;

/** The totals a correction takes. */
const MIN_TOTAL = 1;
const MAX_TOTAL = 99;

const STALE =
  'O combate mudou enquanto você digitava. Nada foi corrigido: confira e toque de novo.';

/**
 * "Corrigir iniciativa" (#1668): one number, and before the tap that counts, the server's word on where it puts the
 * combatant and from which round (`CorrectInitiative` dry run). Only the answer of the last number typed counts. The write
 * sends the answer the master read, so a combat that moved meanwhile refuses it. Closes with `true` once corrected, and
 * with `false` when its combatant leaves the fight or is defeated.
 */
@Component({
  selector: 'app-correct-initiative',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatIconModule, VitalsStepper],
  templateUrl: './correct-initiative.html',
  styleUrl: './correct-initiative.scss',
})
export class CorrectInitiative {
  private readonly api = inject(CombatClient);
  private readonly sheet = injectSheet<CorrectInitiativeData, boolean>();
  private readonly data = this.sheet.data;
  protected readonly inSheet = this.sheet.inSheet;
  protected readonly min = MIN_TOTAL;
  protected readonly max = MAX_TOTAL;

  private readonly all = computed(() => this.data.state.encounter()?.combatants ?? []);
  /** The combatant as the combat has it now. */
  private readonly current = computed(
    () => this.all().find((x) => x.id === this.data.combatant.id) ?? this.data.combatant,
  );
  private readonly revision = computed(() => this.data.state.encounter()?.revision);
  protected readonly title = computed(() => correctionTitle(this.current(), this.all()));
  protected readonly sub = computed(() => {
    const c = this.current();
    const now = `Agora: ${initiativeFormula(c)}`;
    return c.initiativeNext === undefined
      ? now
      : `${now}. Na rodada ${c.initiativeNextRound}: ${c.initiativeNext}.`;
  });

  protected readonly total = signal(
    this.data.combatant.initiativeNext ?? this.data.combatant.initiative ?? MIN_TOTAL,
  );
  private readonly valid = computed(() => {
    const n = this.total();
    return Number.isInteger(n) && n >= MIN_TOTAL && n <= MAX_TOTAL;
  });
  /** The server's answer about the number in the field, `null` while it is awaited. */
  private readonly answer = signal<InitiativeCorrection | null>(null);
  protected readonly error = signal('');
  /** The last question got no answer: the main button asks it again. */
  private readonly failed = signal(false);
  protected readonly busy = signal(false);

  protected readonly line = computed(() => {
    if (!this.valid()) {
      return null;
    }
    const a = this.answer();
    if (a) {
      return correctionLine(this.current(), this.total(), a, this.all());
    }
    return this.error() ? null : CHECKING;
  });
  private readonly takesBack = computed(() => this.answer()?.change === Change.TAKES_BACK);
  protected readonly off = computed(() => {
    if (this.failed()) {
      return false;
    }
    const change = this.answer()?.change;
    return change !== Change.CORRECTS && change !== Change.TAKES_BACK;
  });
  protected readonly label = computed(() => {
    if (this.failed()) {
      return 'Tentar de novo';
    }
    if (this.takesBack()) {
      return 'Desistir da correção';
    }
    return this.off() ? 'Corrigir' : `Corrigir para ${this.total()}`;
  });

  protected readonly stepLabel = (step: number) => (step < 0 ? `Tirar ${-step}` : `Somar ${step}`);

  private timer: ReturnType<typeof setTimeout> | undefined;
  private asking = 0;
  private asked: number | null = null;

  constructor() {
    // While a write is in the air, Esc, the backdrop and "Cancelar" wait for it; the fight's end and a navigation still close.
    effect(() => this.sheet.lock(this.busy()));
    // A new number is asked about after a pause; a combat that moved, at once.
    effect(() => {
      const total = this.total();
      this.revision();
      const me = this.all().find((x) => x.id === this.data.combatant.id);
      untracked(() => {
        // It left the fight or fell: there is nothing to correct.
        if (!me || me.defeated) {
          this.sheet.close(false);
          return;
        }
        const typed = this.asked !== null && this.asked !== total;
        if (typed) {
          this.error.set('');
          // The answer in hand is of another number. A combat that moved keeps it until the new one comes.
          this.answer.set(null);
        }
        this.asked = total;
        if (!this.busy()) {
          this.ask(typed ? ASK_PAUSE_MS : 0);
        }
      });
    });
    inject(DestroyRef).onDestroy(() => this.forget());
  }

  /** Drops the answer on its way. */
  private forget(): void {
    clearTimeout(this.timer);
    this.asking++;
  }

  private ask(pause: number): void {
    this.forget();
    this.failed.set(false);
    if (!this.valid()) {
      this.answer.set(null);
      return;
    }
    const mine = this.asking;
    const total = this.total();
    this.timer = setTimeout(async () => {
      try {
        const answer = await this.api.turn.previewInitiative(
          this.data.campaignId,
          this.data.encounterId,
          this.data.combatant.id,
          total,
        );
        if (mine === this.asking) {
          this.answer.set(answer);
          // A refusal of an earlier question is over; the refused write's words stay with the new line.
          if (this.error() !== STALE) {
            this.error.set('');
          }
        }
      } catch (err) {
        if (mine === this.asking) {
          this.answer.set(null);
          this.failed.set(true);
          this.error.set(combatErrorMessage(err, 'corrigir a iniciativa'));
        }
      }
    }, pause);
  }

  protected async save(): Promise<void> {
    if (this.failed()) {
      this.error.set('');
      this.ask(0);
      return;
    }
    const expected = this.answer();
    if (this.busy() || this.off() || !expected) {
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      // The client keeps the key of one request, so a try after a lost answer repeats it.
      const encounter = await this.api.turn.correctInitiative(
        this.data.campaignId,
        this.data.encounterId,
        this.data.combatant.id,
        this.total(),
        expected,
      );
      this.data.state.apply(encounter);
      this.sheet.close(true);
    } catch (err) {
      const stale = ConnectError.from(err).code === Code.Aborted;
      this.error.set(stale ? STALE : combatErrorMessage(err, 'corrigir a iniciativa'));
      if (stale) {
        this.ask(0);
      }
    } finally {
      this.busy.set(false);
    }
  }

  protected close(): void {
    if (!this.busy()) {
      this.sheet.close(false);
    }
  }
}
