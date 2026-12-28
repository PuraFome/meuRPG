import type { Encounter } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from '../../../../core/combat/combat-client';
import type { CombatState } from '../../../../core/combat/combat-state';
import { beginReleaseWait, type ReleaseMarkIds } from '../../../../core/combat/release-mark';
import type { MasterRelease } from './master-release';

/** How often an open step is reported to the server. */
const HOLD_EVERY_MS = 10_000;

/**
 * Tells the server that the master has the roll step of a player's window open, so it does not pass the window meanwhile: at
 * once, every 10 s while the step still waits for him, at once again when it waits for the dice once more (`observe`), and
 * once more when he goes back from it. Only the reply of the first call is applied: the others change nothing a screen shows,
 * and a late one could bring an old combat back. A creature's window has no pass, and nothing is told of it.
 */
export class MasterReleaseHold {
  private timer: ReturnType<typeof setInterval> | undefined;
  /** The step stopped waiting for the dice: its roll is out, or it is over. */
  private paused = false;

  constructor(
    private readonly release: MasterRelease,
    private readonly api: Pick<CombatClient['attacks'], 'markReactionRolling'>,
    private readonly ids: ReleaseMarkIds,
    private readonly state: CombatState,
  ) {
    if (release.window.reactorIsPlayer) {
      void this.tell((e) => this.state.apply(e));
      this.timer = setInterval(() => {
        if (this.waits()) {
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

  /** Whether the step waits for the dice now: one that does again calls at once, not at the next tick. */
  observe(rolling: boolean): void {
    const again = this.paused && rolling;
    this.paused = !rolling;
    if (again && this.release.window.reactorIsPlayer && !this.release.ended()) {
      void this.tell();
    }
  }

  stop(): void {
    clearInterval(this.timer);
  }

  private waits(): boolean {
    return !this.release.ended() && this.release.rolling();
  }

  private tell(apply: (e: Encounter) => void = () => undefined): Promise<void> {
    return beginReleaseWait(this.api, this.ids, apply);
  }
}
