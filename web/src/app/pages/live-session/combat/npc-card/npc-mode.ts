import { computed, linkedSignal, signal } from '@angular/core';

import { RollMode } from '../../../../../gen/meurpg/play/v1/combat_rolls_pb';
import type { TargetInReach } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { ModeChoice } from '../../../../core/combat/combat-client-types';
import {
  d20Count,
  isUnmarked,
  modeStatus,
  modeWord,
  orNormal,
} from '../../../../core/combat/roll-mode';

/**
 * The master's choice of how an NPC's d20 is rolled, as the player's attack dialog has it: the mode the server suggests
 * for the target, the one the master picked (any mode, with a reason when it differs) and what the roll sends.
 */
export class NpcRollMode {
  /** The mode the master picked; null follows the server's suggestion. */
  readonly picked = signal<RollMode | null>(null);
  readonly reason = signal('');
  readonly suggested = computed(() => orNormal(this.target()?.rollMode ?? RollMode.NORMAL));
  readonly sources = computed(() => this.target()?.sources ?? []);
  readonly withoutMark = computed(() => this.target()?.modeWithoutMark ?? RollMode.UNSPECIFIED);
  readonly criticalOnHit = computed(() => this.target()?.criticalOnHit ?? false);
  readonly chosen = computed<RollMode>(() => this.picked() ?? this.suggested());
  /** The target is known and the mode is settled (a changed mode needs its reason). */
  readonly ready = computed(
    () =>
      !this.target() ||
      modeStatus(
        'free',
        this.suggested(),
        this.chosen(),
        this.reason(),
        null,
        this.withoutMark(),
      ) === 'ready',
  );
  /** What the folded "Como rolar o d20" says: "Vantagem, sugerido", or "Vantagem, escolhida por você". */
  readonly note = computed(() => {
    const mode = this.chosen();
    const own = mode === RollMode.NORMAL ? 'escolhido' : 'escolhida';
    return `${modeWord(mode)}, ${mode === this.suggested() ? 'sugerido' : `${own} por você`}`;
  });
  /** "Como rolar o d20" is open: the master opened it, or a changed mode still asks for its reason. */
  readonly howOpen = linkedSignal<boolean, boolean>({
    source: () => this.ready(),
    computation: (ready, before) => !ready || (before?.value ?? false),
  });
  readonly faceCount = computed(() => d20Count(this.chosen()));
  readonly combine = computed(() => (this.chosen() === RollMode.DISADVANTAGE ? 'lower' : 'higher'));

  constructor(private readonly target: () => TargetInReach | null) {}

  /** A new attack or target starts from its own suggestion. */
  reset(): void {
    this.picked.set(null);
    this.reason.set('');
    this.howOpen.set(false);
  }

  /** What the roll sends about the mode: nothing when the suggestion stands. */
  choice(): ModeChoice | undefined {
    const reason = isUnmarked('free', this.chosen(), this.withoutMark())
      ? ''
      : this.reason().trim();
    return this.chosen() === this.suggested() ? undefined : { mode: this.chosen(), reason };
  }
}
