import { signal, untracked } from '@angular/core';
import type { Observable } from 'rxjs';
import {
  type Encounter,
  EncounterStatus,
  type GetTurnOptionsResponse,
  type OpportunityOffer,
} from '../../../../gen/meurpg/play/v1/combat_pb';
import { offersToAnswer, reactorAttacks } from '../../../core/combat/opportunity';
import { answersOffer, ownDie } from '../../../core/combat/die-first';
import { heldOfferOf } from '../../../core/held-rolls/held-roll-offer';
import { tradesOf } from '../../../core/combat/power-attack-trade';
import { isPlayer } from '../../../core/combat/combat-view';
import { openSheet, trackOpen } from '../../../shared/sheet/sheet-host';
import { AttackSheet, type AttackSheetData } from './attack-sheet/attack-sheet';
import { maneuverDiceOf } from './attack-sheet/attack-sheet-data';
import {
  OpportunitySheet,
  type OpportunityAnswer,
  type OpportunitySheetData,
} from './opportunity/opportunity-sheet';
import type { CombatSheetsContext } from './combat-sheets-context';

/**
 * The sheets of the opportunity attacks: the offer's prompt and the attack sheet that answers it. A player's offers open
 * by themselves, one at a time, under the same rule as every question (`state.questions`).
 */
export class OpportunitySheets {
  /** The offers already asked: each opens by itself once, unless its attack sheet closes without a roll. */
  private readonly offersHandled = new Set<string>();

  /** The attack sheet that answers an offer is on screen. */
  readonly attacking = signal(false);

  /** An offer is asked once more. */
  private readonly again = signal(0);

  constructor(
    private readonly ctx: CombatSheetsContext,
    /** A held roll the attack sheet asks itself; the page does not open a second attack sheet at it. */
    private readonly onHeld: (holdId: string) => void,
  ) {}

  /** The offer waits for a die: a held weapon roll of the character goes before it (the server takes no other roll of
   * that character), and a creature's offer waits while the attack that answers it is held. */
  private dieFirst(e: Encounter, offer: OpportunityOffer): boolean {
    if (ownDie(e, offer.reactorId)) {
      return true;
    }
    const reactor = e.combatants.find((c) => c.id === offer.reactorId);
    const die = reactor ? heldOfferOf(reactor) : undefined;
    return !!die && answersOffer(die, offer);
  }

  /** The first offer this player has not been asked about, and can answer now. */
  private nextOffer(): OpportunityOffer | undefined {
    const e = this.ctx.encounter();
    if (this.ctx.isMaster() || !e || e.status !== EncounterStatus.ACTIVE) {
      return undefined;
    }
    return offersToAnswer(e).find((o) => !this.offersHandled.has(o.id) && !this.dieFirst(e, o));
  }

  /** An offer the player answers opens its prompt by itself (E9-13), one at a time. Call it from an effect. */
  openOffers(): void {
    this.again();
    const questions = this.ctx.state().questions;
    questions.source('offer', () => !!this.nextOffer());
    const offer = this.nextOffer();
    if (offer && !questions.onScreen()) {
      this.offersHandled.add(offer.id);
      untracked(() => this.opportunity(offer));
    }
  }

  /** The player asks for the offer's prompt again, after closing it. */
  openAgain(): void {
    this.offersHandled.clear();
    this.again.update((n) => n + 1);
  }

  /** A sheet with the screen taken while it is up (`state.questions`). */
  private ask<R>(sheet: Observable<R | undefined>): Observable<R | undefined> {
    return this.ctx.state().questions.hold(sheet);
  }

  /** The player's prompt: "O Goblin 2 está saindo do seu alcance. Ataque de oportunidade?" It reads the
   * reactor's attacks itself (its buttons are off until they are in), so an offer is never stuck on a failed read. */
  opportunity(offer: OpportunityOffer): void {
    const e = this.ctx.encounter();
    if (!e) {
      return;
    }
    const data: OpportunitySheetData = {
      campaignId: this.ctx.campaignId(),
      encounterId: e.id,
      offer,
      round: e.round,
      load: async () => {
        const options = await this.ctx.api.moves.turnOptions(
          this.ctx.campaignId(),
          e.id,
          offer.reactorId,
        );
        return {
          options,
          attacks: reactorAttacks(
            offer,
            (options.options?.attacks ?? []).flatMap((a) => (a.attack ? [a.attack] : [])),
          ),
        };
      },
      state: this.ctx.state(),
    };
    this.ask(
      openSheet<OpportunitySheet, OpportunitySheetData, OpportunityAnswer>(
        this.ctx.dialog,
        this.ctx.bottomSheet,
        OpportunitySheet,
        { data, ariaLabel: 'Ataque de oportunidade', alert: true },
      ),
    ).subscribe({
      next: (answer) => {
        if (answer) {
          this.opportunityAttack(offer, answer.attackKey, answer.options, false);
        }
      },
      // A sheet that gave way to a die is asked again once the die is gone.
      complete: () => {
        const now = this.ctx.encounter();
        if (now && ownDie(now, offer.reactorId)) {
          this.offersHandled.delete(offer.id);
        }
      },
    });
  }

  /** The offer is still pending after the attack sheet closed (nobody rolled): it is asked again, it must be answered. */
  private rearm(offer: OpportunityOffer): void {
    const still =
      this.ctx.encounter()?.opportunityOffers.some((o) => o.id === offer.id && o.forYou) ?? false;
    if (still && !this.ctx.isMaster()) {
      this.offersHandled.delete(offer.id);
      this.again.update((n) => n + 1);
    }
  }

  /** "Atacar com <arma>": the attack sheet, with the mover as its target. */
  opportunityAttack(
    offer: OpportunityOffer,
    key: string,
    options: GetTurnOptionsResponse | null | undefined,
    byMaster: boolean,
  ): void {
    const e = this.ctx.encounter();
    const option = options?.options?.attacks.find((a) => a.attack?.key === key);
    const attack = option?.attack;
    if (!e || !attack) {
      return;
    }
    const reactor = e.combatants.find((c) => c.id === offer.reactorId);
    const data: AttackSheetData = {
      campaignId: this.ctx.campaignId(),
      encounterId: e.id,
      attackerId: offer.reactorId,
      master: byMaster && !!reactor && !isPlayer(reactor),
      round: e.round,
      attack,
      // The mover's own row of this attack: its duplicates (Reflexos) are known from the start.
      targets:
        options?.attackTargets
          .find((t) => t.attackKey === key)
          ?.targets.filter((t) => t.combatantId === offer.moverId) ?? [],
      diceMode: this.ctx.diceMode(),
      preference: this.ctx.preference(),
      state: this.ctx.state(),
      asReaction: true,
      // A d20 this sheet keeps is its own question: the page does not open a second attack sheet at it.
      onHeld: (holdId) => this.onHeld(holdId),
      maneuverDice: maneuverDiceOf(options, attack, !byMaster),
      powerAttacks: tradesOf(option),
      opportunity: {
        offerId: offer.id,
        targetId: offer.moverId,
        targetLabel: offer.moverLabel,
        byMaster,
      },
    };
    const sheet = openSheet<AttackSheet, AttackSheetData, boolean>(
      this.ctx.dialog,
      this.ctx.bottomSheet,
      AttackSheet,
      {
        data,
        ariaLabel: `Ataque de oportunidade com ${attack.namePt || attack.name}`,
        labelledBy: 'sheet-t',
      },
    );
    // A player's answer to an offer is a question's sheet; the master's attack for an NPC is not.
    if (byMaster) {
      sheet.subscribe(() => this.rearm(offer));
      return;
    }
    trackOpen(this.attacking, this.ask(sheet), { next: () => this.rearm(offer) });
  }
}
