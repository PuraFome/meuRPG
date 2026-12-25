import {
  type Encounter,
  EncounterStatus,
  type GetTurnOptionsResponse,
  type HeldRollOffer,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatSheets } from './combat-sheets';

/** What the page knows when it looks for a held roll to ask by itself. */
export interface HeldPage {
  readonly sheets: CombatSheets;
  readonly isMaster: boolean;
  readonly encounter: Encounter | null;
  readonly ownId: string;
  readonly options: GetTurnOptionsResponse | null;
}

/** The held roll whose question the page opens by itself: not asked yet, with its attack in the options, and with no
 * sheet of its own (an attack sheet, or the window of a readied release) to ask it. */
export function heldToOpen(held: HeldRollOffer | null, page: HeldPage): HeldRollOffer | null {
  const { sheets } = page;
  if (
    page.isMaster ||
    !held ||
    page.encounter?.status !== EncounterStatus.ACTIVE ||
    sheets.inspirationHandled.has(held.holdId) ||
    sheets.attackOpen() ||
    sheets.reactions.asksHeld(page.ownId, held)
  ) {
    return null;
  }
  // The turn options arrive after the combat: the question opens when its attack is in them.
  const attacks = page.options?.options?.attacks ?? [];
  return attacks.some((a) => a.attack?.key === held.attackKey) ? held : null;
}
