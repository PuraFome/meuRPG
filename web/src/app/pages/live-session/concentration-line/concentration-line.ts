import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';

import { CastingBlockedReason } from '../../../../gen/meurpg/play/v1/casting_pb';
import { EncounterBlockedReason } from '../../../../gen/meurpg/play/v1/combat_pb';
import { CastingClient } from '../../../core/casting/casting-client';
import { castingBlocked, castingErrorText } from '../../../core/casting/casting-errors';
import { CombatClient } from '../../../core/combat/combat-client';
import { combatErrorMessage, encounterBlocked } from '../../../core/combat/combat-errors';
import { newKey } from '../../../core/connect/idempotency';
import type { ConcentrationLineData } from './concentration-line.types';

type Phase =
  | { at: 'waiting' }
  | { at: 'busy' }
  | { at: 'refused'; why: string }
  | { at: 'asked' }
  | { at: 'rolled'; total: number; kept: boolean }
  | { at: 'lost' }
  | { at: 'gone' };

/**
 * The line under a saved "Dano/Cura" and under a trap's applied damage (#1627): who concentrates on what, the DC, and
 * the one button of the case ("Pedir o teste", "Rolar o teste", "Perdeu a concentração"). Ignoring it changes nothing.
 * The host keeps it inside a `role="status"` region that is on the page before the line arrives.
 */
@Component({
  selector: 'app-concentration-line',
  imports: [MatButtonModule, MatIconModule],
  templateUrl: './concentration-line.html',
  styleUrl: './concentration-line.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConcentrationLine {
  private readonly combat = inject(CombatClient);
  private readonly casting = inject(CastingClient);

  readonly line = input.required<ConcentrationLineData>();
  /** A request is in the air: the host's sheet must not close under it. */
  readonly busyChange = output<boolean>();
  /** The button left the line (it was answered, or the concentration is over): the host takes the focus. */
  readonly resolved = output<void>();

  private readonly phase = signal<Phase>({ at: 'waiting' });
  /** One key for the line's button: a press again after a failure is a retry of the same one. */
  private key = '';

  /** The combat read again says the combatant concentrates on nothing. */
  private readonly over = computed(() => {
    const target = this.line().target;
    if (target.mode === 'outside') {
      return false;
    }
    const combatant = target.state.encounter()?.combatants.find((c) => c.id === target.combatantId);
    return combatant !== undefined && !combatant.concentrationSpell;
  });

  protected readonly view = computed<Phase>(() => {
    const phase = this.phase();
    const waits = phase.at === 'waiting' || phase.at === 'refused';
    return waits && this.over() ? { at: 'gone' } : phase;
  });
  protected readonly action = computed(() => {
    switch (this.line().target.mode) {
      case 'character':
        return 'Pedir o teste';
      case 'creature':
        return 'Rolar o teste';
      default:
        return 'Perdeu a concentração';
    }
  });

  constructor() {
    effect(() => {
      if (this.over() && this.phase().at === 'waiting') {
        this.resolved.emit();
      }
    });
  }

  protected async press(): Promise<void> {
    if (this.phase().at === 'busy') {
      return;
    }
    this.key ||= newKey();
    this.phase.set({ at: 'busy' });
    this.busyChange.emit(true);
    try {
      this.phase.set(await this.call(this.key));
    } catch (err) {
      this.phase.set(this.refusal(err));
    } finally {
      this.busyChange.emit(false);
    }
    if (this.phase().at !== 'refused') {
      this.resolved.emit();
    }
  }

  private async call(key: string): Promise<Phase> {
    const target = this.line().target;
    if (target.mode === 'outside') {
      await this.casting.end(target.campaignId, target.castId, key);
      return { at: 'lost' };
    }
    const res = await this.combat.combatants.askConcentrationSave(
      target.campaignId,
      target.encounterId,
      target.combatantId,
      target.damage,
      key,
    );
    target.state.apply(res.encounter);
    // No roll: the save waits in its window.
    return res.roll && res.kept !== undefined
      ? { at: 'rolled', total: res.roll.total, kept: res.kept }
      : { at: 'asked' };
  }

  private refusal(err: unknown): Phase {
    const target = this.line().target;
    if (target.mode === 'outside') {
      if (castingBlocked(err)?.reason === CastingBlockedReason.CAST_NOT_ACTIVE) {
        return { at: 'gone' };
      }
      return {
        at: 'refused',
        why:
          ConnectError.from(err, Code.Unavailable).code === Code.Unavailable
            ? 'Não deu para encerrar a magia: o servidor não respondeu. Tente de novo.'
            : castingErrorText(err),
      };
    }
    const connectErr = ConnectError.from(err, Code.Unavailable);
    // A refusal with no typed reason is "the combatant is not concentrating".
    if (connectErr.code === Code.FailedPrecondition && connectErr.details.length === 0) {
      return { at: 'gone' };
    }
    if (encounterBlocked(err)?.reason === EncounterBlockedReason.CONCENTRATION_SAVE_PENDING) {
      return { at: 'asked' };
    }
    const what = target.mode === 'character' ? 'pedir o teste' : 'rolar o teste';
    return { at: 'refused', why: combatErrorMessage(err, what) };
  }
}
