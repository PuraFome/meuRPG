import type { Standing } from '../../../../shared/sheet/fight-sheets';
import { sheetStands } from '../../../../shared/sheet/turn-standing';
import { waitStanding } from '../../../../shared/sheet/wait-standing';
import { damageLeft } from '../damage-left';
import type { CastDamage } from './cast-damage';
import type { CastState } from './cast-state';
import type { CastWaiting } from './cast-waiting';

/** Tells `FightSheets` where the cast sheet stands (`Standing`). Call it in the sheet's injection context. */
export function castStands(
  s: CastState,
  damage: CastDamage,
  waiting: CastWaiting,
  notice: () => unknown,
  close: () => void,
): void {
  const { data } = s;
  const left = damageLeft({
    ...data,
    actorId: data.casterId,
    ids: () =>
      damage
        .groups()
        .flat()
        .map((p) => p.id),
  });
  const standing = (): Standing => {
    if (s.busy()) {
      return 'waits';
    }
    if (notice()) {
      return 'apart';
    }
    if (waiting.questions.held.offer()) {
      return 'waits';
    }
    if (damage.owed()) {
      return left() ? 'settled' : 'waits';
    }
    if (waiting.on()) {
      return waitStanding(waiting.wait) ?? 'waits';
    }
    if (s.done()) {
      return 'result';
    }
    // The release of a readied spell belongs to its window, not to a turn.
    return data.release ? 'apart' : 'unsent';
  };
  sheetStands(standing, close);
}
