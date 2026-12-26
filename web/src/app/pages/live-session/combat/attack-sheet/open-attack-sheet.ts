import { openSheet } from '../../../../shared/sheet/sheet-host';
import type { AttackOpen, CombatSheetsContext } from '../combat-sheets-context';
import { AttackSheet } from './attack-sheet';
import { attackAriaLabel } from './attack-sheet-data';
import type { AttackSheetData } from './attack-sheet-types';

/** The attack sheet on screen, named by its attack. */
export function openAttackSheet(ctx: CombatSheetsContext, req: AttackOpen, data: AttackSheetData) {
  return openSheet<AttackSheet, AttackSheetData, boolean>(
    ctx.dialog,
    ctx.bottomSheet,
    AttackSheet,
    {
      data,
      ariaLabel: attackAriaLabel(data.attack, req.asReaction ?? false, req.who, data.givenUpAttack),
      labelledBy: 'sheet-t',
    },
  );
}
