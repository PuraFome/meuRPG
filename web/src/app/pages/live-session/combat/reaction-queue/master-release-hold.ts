import type { CombatClient } from '../../../../core/combat/combat-client';
import type { CombatState } from '../../../../core/combat/combat-state';
import { beginReleaseWait, type ReleaseMarkIds } from '../../../../core/combat/release-mark';
import type { MasterRelease } from './master-release';

/** How often an open step is reported to the server. */
const HOLD_EVERY_MS = 10_000;

/**
 * Tells the server that the master has the roll step of a player's window open, so it does not pass the window meanwhile: at
 * once, every 10 s while the step still waits for him, and once more when he goes back from it. A creature's window has no
 * pass, and nothing is told of it.
 */
export class MasterReleaseHold {
  private timer: ReturnType<typeof setInterval> | undefined;
  /** A call on its way: the next tick is skipped. */
  private calling = false;

  constructor(
    private readonly release: MasterRelease,
    private readonly api: Pick<CombatClient['attacks'], 'markReactionRolling'>,
    private readonly ids: ReleaseMarkIds,
    private readonly state: CombatState,
  ) {
    if (release.window.reactorIsPlayer) {
      void this.tell();
      this.timer = setInterval(() => {
        if (!this.calling && this.waits()) {
          void this.tell();
        }
      }, HOLD_EVERY_MS);
    }
  }

  /** The master goes back from the step: the server counts from here. Call it before the step is closed. */
  back(): void {
    if (this.release.window.reactorIsPlayer && this.waits()) {
      void this.tell();
    }
  }

  stop(): void {
    clearInterval(this.timer);
  }

  private waits(): boolean {
    return !this.release.ended() && this.release.rolling();
  }

  private async tell(): Promise<void> {
    this.calling = true;
    await beginReleaseWait(this.api, this.ids, (e) => this.state.apply(e));
    this.calling = false;
  }
}
