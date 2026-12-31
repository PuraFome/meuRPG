import { openSheet } from '../../../../shared/sheet/sheet-host';
import { undoFollow } from '../../../../core/combat/undone-watch';
import {
  type AttackOpen,
  type CombatSheetsContext,
  liveOptionsOf,
  readingOptionsOf,
} from '../combat-sheets-context';
import { AttackSheet } from './attack-sheet';
import { attackAriaLabel, attackSheetData } from './attack-sheet-data';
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

/** What the attack sheet is handed, as the fight is now; `null` when there is nothing to open. */
export function attackNow(
  ctx: CombatSheetsContext,
  req: AttackOpen,
  onHeld: (holdId: string) => void,
): AttackSheetData | null {
  const e = ctx.encounter();
  const attacker = req.who ?? ctx.own();
  if (!e || !attacker) {
    return null;
  }
  return attackSheetData({
    key: req.key,
    campaignId: ctx.campaignId(),
    encounter: e,
    attacker,
    options: req.who ? req.creatureOpts : ctx.options(),
    diceMode: ctx.diceMode(),
    preference: ctx.preference(),
    state: ctx.state(),
    undo: undoFollow(ctx),
    master: ctx.isMaster(),
    asReaction: req.asReaction ?? false,
    useExtraAction: req.useExtraAction ?? false,
    catchWindowId: req.catchWindowId ?? '',
    resume: req.resume,
    held: req.held,
    live: liveOptionsOf(ctx, attacker.id, !!req.who),
    reading: readingOptionsOf(ctx, attacker.id, !!req.who),
    thrown: req.thrown,
    legendary: req.legendary,
    onHeld: onHeld,
  });
}
