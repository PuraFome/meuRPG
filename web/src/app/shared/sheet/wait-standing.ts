import type { CastWaitWatch } from '../../core/combat/cast-wait';
import type { Standing } from './turn-standing';

/** Where a sheet whose cast is held stands: it waits until the wait is over. `null` with nothing held. */
export function waitStanding(wait: CastWaitWatch): Standing | null {
  if (!wait.held()) {
    return null;
  }
  const kind = wait.state()?.kind;
  return kind === 'answered' || kind === 'ended' ? 'result' : 'waits';
}
