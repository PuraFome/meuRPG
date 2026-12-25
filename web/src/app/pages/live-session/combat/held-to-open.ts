import {
  type Encounter,
  EncounterStatus,
  type GetTurnOptionsResponse,
  type HeldRollOffer,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { questionsWaitingForDie } from '../../../core/combat/die-first';
import type { CombatSheets } from './combat-sheets';

/** What the page knows when it looks for a held roll to ask by itself. */
export interface HeldPage {
  readonly sheets: CombatSheets;
  readonly isMaster: boolean;
  readonly encounter: Encounter | null;
  readonly ownId: string;
  readonly options: GetTurnOptionsResponse | null;
}

/** The held rolls whose question the page opens by itself: each once, and once more for each question that comes to wait
 * for it while its sheet is closed. */
export class HeldAsking {
  /** The waiting questions the die was already asked for, or that came while its sheet was up. */
  private readonly counted = new Set<string>();

  /** Counts the questions that wait while a sheet that asks the die is up. Call it from an effect. */
  note(held: HeldRollOffer | null, page: HeldPage): void {
    if (held && page.sheets.inspirationHandled.has(held.holdId) && this.asking(held, page)) {
      this.count(page.encounter);
    }
  }

  /** The held roll to open now, or `null`: it needs its attack in the options and no sheet that asks it already. */
  next(held: HeldRollOffer | null, page: HeldPage): HeldRollOffer | null {
    const { sheets, encounter } = page;
    if (
      page.isMaster ||
      !held ||
      encounter?.status !== EncounterStatus.ACTIVE ||
      sheets.attackOpen() ||
      sheets.reactions.asksHeld(page.ownId, held)
    ) {
      return null;
    }
    if (
      sheets.inspirationHandled.has(held.holdId) &&
      (this.asking(held, page) ||
        questionsWaitingForDie(encounter).every((id) => this.counted.has(id)))
    ) {
      return null;
    }
    // The turn options arrive after the combat: the question opens when its attack is in them.
    const attacks = page.options?.options?.attacks ?? [];
    return attacks.some((a) => a.attack?.key === held.attackKey) ? held : null;
  }

  /** The die's sheet opened: what waits now is counted. */
  opened(holdId: string, page: HeldPage): void {
    page.sheets.inspirationHandled.add(holdId);
    this.count(page.encounter);
  }

  private asking(held: HeldRollOffer, page: HeldPage): boolean {
    const { sheets } = page;
    return (
      sheets.attackOpen() ||
      sheets.opportunities.attacking() ||
      sheets.reactions.asksHeld(page.ownId, held)
    );
  }

  private count(encounter: Encounter | null): void {
    for (const id of encounter ? questionsWaitingForDie(encounter) : []) {
      this.counted.add(id);
    }
  }
}
