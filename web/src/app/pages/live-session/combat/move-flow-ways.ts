import { computed, effect, signal, untracked } from '@angular/core';

import { type Combatant, type Encounter, MoveMode } from '../../../../gen/meurpg/play/v1/combat_pb';
import { currentCombatant } from '../../../core/combat/combat-view';
import type { MoveOptionsState } from '../../../core/combat/move-options-state';
import type { WayChoice } from '../../../core/combat/move-ways';

/** What `FlowWays` reads from the move flow. */
export interface FlowWaysContext {
  readonly options: MoveOptionsState;
  readonly encounter: () => Encounter | null;
  readonly isMaster: () => boolean;
  readonly mover: () => Combatant | null;
  /** There is no jump in the air: the long jump's reads stop. */
  readonly noJump: () => void;
}

/**
 * "A pé" or "Voando" of the move flow (#1229): the way chosen for one creature, which nothing sends until it moves; the choice
 * of the "Mover" page and of the master's map head. Build it in an injection context: it forgets the choice each turn.
 */
export class FlowWays {
  private readonly way = signal<{ readonly id: string; readonly mode: MoveMode } | null>(null);
  /** The "Mover" page's choice, when the server offers one to the mover. */
  readonly ofMover = computed(() => this.choiceOf(this.ctx.mover()?.id));
  /** The same in the head of the master's map, on the turn of a creature that has both ways; never held back. */
  readonly ofMaster = computed(() => {
    const who = this.current();
    const choice = this.ctx.isMaster() && who?.placed ? this.choiceOf(who.id) : null;
    return choice && who ? { ...choice, takeOffBlocked: false, name: who.label } : null;
  });

  constructor(private readonly ctx: FlowWaysContext) {
    // Each turn, the choice opens on where the creature is.
    let turn = '';
    effect(() => {
      const e = this.ctx.encounter();
      const now = `${e?.currentCombatantId}:${e?.round}`;
      if (now !== turn) {
        turn = now;
        untracked(() => this.reset());
      }
    });
  }

  reset(): void {
    this.way.set(null);
  }

  /** The way the reads of a creature are asked in: the one chosen, or none. */
  chosen(id: string): MoveMode {
    const way = this.way();
    return way?.id === id ? way.mode : MoveMode.UNSPECIFIED;
  }

  /** The way a move of the creature is sent with: the one chosen, else the one the answer opened on. */
  sent(id: string): MoveMode {
    const read = this.ctx.options.ways();
    return this.chosen(id) || (read?.combatantId === id ? read.mode : MoveMode.UNSPECIFIED);
  }

  /** "A pé ou voando" on the "Mover" page. */
  setMover(mode: MoveMode): void {
    this.choose(this.ctx.mover()?.id, mode);
  }

  /** The same, in the head of the master's map: how the creature's next drags are paid. */
  setMaster(mode: MoveMode): void {
    this.choose(this.current()?.id, mode);
  }

  private current(): Combatant | null {
    const e = this.ctx.encounter();
    return e ? currentCombatant(e) : null;
  }

  private choose(id: string | undefined, mode: MoveMode): void {
    if (!id) {
      return;
    }
    this.way.set({ id, mode });
    if (mode === MoveMode.FLY) {
      this.ctx.noJump();
    }
  }

  private choiceOf(id: string | undefined): WayChoice | null {
    const read = this.ctx.options.ways();
    if (!read || read.combatantId !== id) {
      return null;
    }
    const known = !this.ctx.options.failed();
    return {
      selected: this.chosen(read.combatantId) || read.mode,
      walkDft: known ? read.walkDft : null,
      flyDft: known ? read.flyDft : null,
      takeOffBlocked: read.takeOffBlocked,
    };
  }
}
