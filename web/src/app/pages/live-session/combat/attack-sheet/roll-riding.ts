import type { ManeuverDieOption } from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { AttackEffects } from '../../../../core/combat/combat-client-types';
import type { AttackSheetData } from './attack-sheet-types';
import type { PowerTrade } from './power-trade';

/** The weapon-attack table dice by key, with the uses left, for the offer. */
export function usesByKey(options: readonly ManeuverDieOption[]) {
  return Object.fromEntries(
    options.flatMap((o) =>
      o.die
        ? [
            [
              o.die.key,
              { resource: o.die.resource, left: o.usesLeft, resourceNamePt: o.resourceNamePt },
            ],
          ]
        : [],
    ),
  );
}

/** What rides on the attack besides the d20: the effects' dice, the table die, the power attack trade and the Inspiração. */
export function rollRiding(
  data: AttackSheetData,
  extra: readonly number[],
  maneuverKey: string,
  trade: ReturnType<PowerTrade['picked']>,
  spend: boolean,
): AttackEffects {
  return {
    extraDieFaces: extra,
    useExtraAction: data.useExtraAction ?? false,
    ...(maneuverKey ? { maneuverKey } : {}),
    ...(trade ? { powerAttackKey: trade.key } : {}),
    legendaryOption: data.legendary?.option ?? '',
    ...(spend ? { spendFavor: true } : {}),
  };
}
