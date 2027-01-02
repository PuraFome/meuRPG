import type { CastWaitWatch } from '../../core/combat/cast-wait';
import type { Standing } from './fight-sheets';

/** Where a sheet whose cast is held stands: it waits until the wait is over, with nothing to read. `null` with none held. */
export function waitStanding(wait: CastWaitWatch): Standing | null {
  if (!wait.held()) {
    return null;
  }
  const kind = wait.state()?.kind;
  return kind === 'answered' || kind === 'ended' ? 'settled' : 'waits';
}
