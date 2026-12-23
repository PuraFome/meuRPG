import { type Signal, computed, signal } from '@angular/core';

import type { JumpLimits } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { JumpMode } from '../../../../core/combat/jump-plan';
import { newKey } from '../../../../core/connect/idempotency';
import type { SpendJump } from '../../../../core/combat/combat-client-types';
import {
  FIRST_PICK,
  type SpendMode,
  type SpendPick,
  type SpendSubject,
  type SpendView,
  spendView,
  stepPick,
} from '../../../../core/combat/theatre-jump';

/**
 * What is chosen on "Gastar movimento" and on the master's "Movimento": how to move, the kind of jump, the running start, the
 * number and the landing. Any change keeps the number, lowered to the new limit by the view, drops the error of the last try and
 * makes a new idempotency key: a new request, not a retry.
 */
export class SpendChoice {
  private readonly pick = signal<SpendPick>(FIRST_PICK);
  readonly landingDifficult = signal(false);
  /** The key of the request as it stands now. */
  key = newKey();

  readonly view: Signal<SpendView>;

  constructor(
    who: () => SpendSubject | null,
    jumps: () => JumpLimits | null | undefined,
    master: boolean,
    private readonly changed: () => void,
  ) {
    this.view = computed(() =>
      spendView(
        who() ?? { movementLeftDft: 0, movementLeftFt: 0, crawling: false },
        jumps() ?? null,
        this.pick(),
        master,
      ),
    );
  }

  private set(next: Partial<SpendPick>): void {
    this.pick.update((p) => ({ ...p, ...next }));
    this.touch();
  }

  private touch(): void {
    this.key = newKey();
    this.changed();
  }

  setMode(mode: SpendMode): void {
    this.set({ mode });
  }

  setKind(kind: JumpMode): void {
    this.set({ kind });
  }

  setRunning(running: boolean): void {
    this.set({ running });
  }

  setLanding(difficult: boolean): void {
    this.landingDifficult.set(difficult);
    this.touch();
  }

  step(direction: -1 | 1): void {
    const next = stepPick(this.pick(), this.view(), direction);
    if (next !== this.pick()) {
      this.pick.set(next);
      this.touch();
    }
  }

  /** Back to the start: another creature or another turn. */
  reset(): void {
    this.pick.set(FIRST_PICK);
    this.landingDifficult.set(false);
    this.key = newKey();
  }

  /** What `SpendMovement` is asked: whole feet walked, or the jump. */
  request(): { readonly distanceFt: number; readonly jump?: SpendJump } {
    const v = this.view();
    if (!v.jumping) {
      return { distanceFt: v.ft };
    }
    return {
      distanceFt: 0,
      jump: {
        kind: v.kind,
        dft: v.jumpDft,
        runningStart: v.running,
        landingDifficult: v.kind === 'long' && this.landingDifficult(),
      },
    };
  }
}
