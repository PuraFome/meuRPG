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

import { CastingBlockedReason, OutsideCastStatus } from '../../../../gen/meurpg/play/v1/casting_pb';
import { CastingClient } from '../../../core/casting/casting-client';
import { castingBlocked, castingErrorText } from '../../../core/casting/casting-errors';
import { CombatClient } from '../../../core/combat/combat-client';
import { combatErrorMessage } from '../../../core/combat/combat-errors';
import { newKey } from '../../../core/connect/idempotency';
import type { ConcentrationLineData } from './concentration-line.types';

/** Failures that say nothing of what the server did with the call. */
const NO_ANSWER: readonly Code[] = [
  Code.Unavailable,
  Code.Unknown,
  Code.DeadlineExceeded,
  Code.Internal,
  Code.Canceled,
];

type Phase =
  | { at: 'waiting' }
  | { at: 'busy' }
  /** `lost`: the server gave no answer, so the call may have been made. */
  | { at: 'refused'; why: string; lost?: boolean }
  | { at: 'asked' }
  | { at: 'rolled'; total: number; kept: boolean }
  | { at: 'lost' }
  | { at: 'gone' };

/**
 * The line under a saved "Dano/Cura" and under a trap's applied damage (#1627): who concentrates on what, the DC, and
 * the one button of the case ("Pedir o teste", "Rolar o teste", "Perdeu a concentração"). Ignoring it changes nothing.
 * The host keeps it inside a `role="status"` region that is on the page before the line arrives, and draws `refused`
 * in a `role="alert"` of its own, outside that region.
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

  /** Why the last press was refused; empty when a new press starts. */
  readonly refused = output<string>();

  private readonly phase = signal<Phase>({ at: 'waiting' });
  /** One key per call of the line's button: a press again after a failure is a retry of the same one. */
  private readonly keys = new Map<'ask' | 'end' | 'abandon', string>();
  /** A call that ends the cast got no answer: the cast being gone may be its doing. */
  private unanswered = false;

  /** The combat read again says the combatant concentrates on nothing. */
  private readonly over = computed(() => {
    const target = this.line().target;
    if (target.mode === 'outside') {
      return false;
    }
    const combatant = target.state.encounter()?.combatants.find((c) => c.id === target.combatantId);
    return combatant !== undefined && !combatant.concentrationSpell;
  });

  /** The concentration is over and the line has nothing left to say: it was never pressed, or the server refused the
   * press. A press whose answer may be lost keeps its refusal and its retry. */
  private readonly left = computed(() => {
    const phase = this.phase();
    return this.over() && (phase.at === 'waiting' || (phase.at === 'refused' && !phase.lost));
  });
  protected readonly view = computed<Phase>(() => (this.left() ? { at: 'gone' } : this.phase()));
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
      if (this.left()) {
        // The host takes the refusal away with the line.
        this.refused.emit('');
        this.resolved.emit();
      }
    });
  }

  protected async press(): Promise<void> {
    if (this.phase().at === 'busy') {
      return;
    }
    this.refused.emit('');
    this.phase.set({ at: 'busy' });
    this.busyChange.emit(true);
    try {
      this.phase.set(await this.call());
    } catch (err) {
      const phase = this.refusal(err);
      this.phase.set(phase);
      if (phase.at === 'refused') {
        this.refused.emit(phase.why);
      }
    } finally {
      this.busyChange.emit(false);
    }
    if (this.phase().at !== 'refused') {
      this.resolved.emit();
    }
  }

  private keyFor(call: 'ask' | 'end' | 'abandon'): string {
    let key = this.keys.get(call);
    if (!key) {
      key = newKey();
      this.keys.set(call, key);
    }
    return key;
  }

  private async call(): Promise<Phase> {
    const target = this.line().target;
    if (target.mode === 'outside') {
      return this.loseOutside(target.campaignId, target.castId);
    }
    const res = await this.combat.combatants.askConcentrationSave(
      target.campaignId,
      target.encounterId,
      target.combatantId,
      target.damage,
      this.keyFor('ask'),
    );
    target.state.apply(res.encounter);
    // No roll: the save waits in its window.
    return res.roll && res.kept !== undefined
      ? { at: 'rolled', total: res.roll.total, kept: res.kept }
      : { at: 'asked' };
  }

  /**
   * "Perdeu a concentração" outside a combat: the cast is read first, because the server answers success for a spell
   * that is over. One being cast is stopped, one that lasts is ended. When it changed between the read and the call,
   * it is read once more.
   */
  private async loseOutside(campaignId: string, castId: string): Promise<Phase> {
    for (let again = true; ; again = false) {
      const cast = (await this.casting.list(campaignId)).active.find((c) => c.id === castId);
      if (!cast) {
        return { at: this.unanswered ? 'lost' : 'gone' };
      }
      try {
        if (cast.status !== OutsideCastStatus.CASTING) {
          await this.casting.end(campaignId, castId, this.keyFor('end'));
          return { at: 'lost' };
        }
        const res = await this.casting.abandon(campaignId, castId, this.keyFor('abandon'));
        // Stopping a spell that finished meanwhile changes nothing and answers success.
        if (res.cast?.status !== OutsideCastStatus.ACTIVE) {
          return { at: 'lost' };
        }
        if (!again) {
          throw new ConnectError('the cast keeps changing', Code.Aborted);
        }
      } catch (err) {
        const reason = castingBlocked(err)?.reason;
        const raced =
          reason === CastingBlockedReason.CAST_NOT_ACTIVE ||
          reason === CastingBlockedReason.CAST_NOT_GOING;
        if (raced && again) {
          continue;
        }
        this.unanswered ||= NO_ANSWER.includes(ConnectError.from(err, Code.Unavailable).code);
        throw err;
      }
    }
  }

  private refusal(err: unknown): Phase {
    const target = this.line().target;
    const connectErr = ConnectError.from(err, Code.Unavailable);
    if (target.mode === 'outside') {
      if (connectErr.code === Code.NotFound) {
        return { at: 'gone' };
      }
      return {
        at: 'refused',
        why:
          connectErr.code === Code.Unavailable
            ? 'Não deu para encerrar a magia: o servidor não respondeu. Tente de novo.'
            : castingErrorText(err),
      };
    }
    // A refusal with no typed reason is "the combatant is not concentrating".
    if (connectErr.code === Code.FailedPrecondition && connectErr.details.length === 0) {
      return { at: 'gone' };
    }
    const what = target.mode === 'character' ? 'pedir o teste' : 'rolar o teste';
    return {
      at: 'refused',
      why: combatErrorMessage(err, what),
      lost: NO_ANSWER.includes(connectErr.code),
    };
  }
}
