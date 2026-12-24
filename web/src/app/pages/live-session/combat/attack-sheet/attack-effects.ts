import type { AttackEffects } from '../../../../core/combat/combat-client-types';
import type { AttackSheetData } from './attack-sheet-types';
import type { PowerTrade } from './power-trade';

/** What rides on the attack besides the d20: the effects' dice, the table die, the power attack trade and the Inspiração. */
export function attackEffectsOf(
  data: AttackSheetData,
  picked: {
    readonly extra: readonly number[];
    readonly maneuverKey: string;
    readonly trade: ReturnType<PowerTrade['picked']>;
    readonly spend: boolean;
  },
): AttackEffects {
  const { extra, maneuverKey, trade, spend } = picked;
  return {
    extraDieFaces: extra,
    useExtraAction: data.useExtraAction ?? false,
    ...(maneuverKey ? { maneuverKey } : {}),
    ...(trade ? { powerAttackKey: trade.key } : {}),
    legendaryOption: data.legendary?.option ?? '',
    ...(spend ? { spendFavor: true } : {}),
  };
}
