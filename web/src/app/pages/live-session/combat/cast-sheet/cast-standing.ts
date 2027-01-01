import type { Standing } from '../../../../shared/sheet/fight-sheets';
import { sheetStands } from '../../../../shared/sheet/turn-standing';
import { waitStanding } from '../../../../shared/sheet/wait-standing';
import { damageLeft } from '../damage-left';
import type { CastDamage } from './cast-damage';
import type { CastQuestions } from './cast-questions';
import type { CastState } from './cast-state';
import type { CastWaiting } from './cast-waiting';

/** What the cast sheet's standing is read from. */
export interface CastStood {
  readonly s: CastState;
  readonly damage: CastDamage;
  readonly questions: CastQuestions;
  readonly waiting: CastWaiting;
  readonly notice: () => unknown;
  /** The release of a readied spell: it belongs to its window, not to a turn. */
  readonly release: unknown;
}

/** Tells `FightSheets` where the cast sheet stands (`Standing`). Call it in the sheet's injection context. */
export function castStands(cast: CastStood, close: () => void): void {
  const { data } = cast.s;
  const left = damageLeft({
    ...data,
    actorId: data.casterId,
    ids: () =>
      cast.damage
        .groups()
        .flat()
        .map((p) => p.id),
  });
  sheetStands(() => castStanding(cast, left), close);
}

function castStanding(cast: CastStood, left: () => boolean): Standing {
  const { s, damage, questions, waiting } = cast;
  if (s.busy()) {
    return 'waits';
  }
  if (cast.notice()) {
    return 'apart';
  }
  if (questions.held.offer()) {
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
  return cast.release ? 'apart' : 'unsent';
}
