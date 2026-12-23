import { computed, effect, signal, untracked } from '@angular/core';

import { type Combatant, type Encounter, MoveMode } from '../../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from '../../../core/combat/combat-client';
import type { Square } from '../../../core/combat/combat-grid';
import { MoveOptionsState } from '../../../core/combat/move-options-state';
import type { WayChoice } from '../../../core/combat/move-ways';
import { headFlyer } from './move-flow-subject';

/** What `FlowWays` reads from the move flow. */
export interface FlowWaysContext {
  readonly api: Pick<CombatClient, 'moves'>;
  readonly campaignId: () => string;
  /** Whose options `options` holds: its choice is read from there. */
  readonly subject: () => string | null;
  readonly options: MoveOptionsState;
  readonly encounter: () => Encounter | null;
  readonly isMaster: () => boolean;
  readonly mover: () => Combatant | null;
  /** There is no jump in the air: the long jump's reads stop. */
  readonly noJump: () => void;
}

/**
 * "A pé" or "Voando" of the move flow (#1229): the way chosen for each creature, which nothing sends until it moves; the choice
 * of the "Mover" page and of the master's map head. The head has one choice for every creature whose drag is paid now, so it
 * reads the options of those `options` does not hold. Build it in an injection context: it forgets the choices each turn.
 */
export class FlowWays {
  private readonly picked = signal<ReadonlyMap<string, MoveMode>>(new Map());
  /** The options of the master's other paid flyers, by combatant. */
  private readonly extras = signal<ReadonlyMap<string, MoveOptionsState>>(new Map());
  /** The "Mover" page's choice, when the server offers one to the mover. */
  readonly ofMover = computed(() => this.choiceOf(this.ctx.mover()?.id));
  /** The same in the head of the master's map, one for each creature `headFlyer` names that has both ways; never held back. */
  readonly ofMaster = computed(() => {
    const e = this.ctx.encounter();
    if (!e || !this.ctx.isMaster()) {
      return [];
    }
    return e.combatants
      .filter((c) => headFlyer(e, c))
      .flatMap((c) => {
        const choice = this.choiceOf(c.id);
        return choice ? [{ ...choice, takeOffBlocked: false, id: c.id, name: c.label }] : [];
      });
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
    effect(() => {
      const e = this.ctx.encounter();
      const subject = this.ctx.subject();
      const who =
        e && this.ctx.isMaster()
          ? e.combatants.filter((c) => c.id !== subject && headFlyer(e, c)).map((c) => c.id)
          : [];
      void e?.revision;
      const modes = who.map((id) => this.chosen(id));
      untracked(() => this.readExtras(e?.id ?? '', who, modes));
    });
  }

  reset(): void {
    this.picked.set(new Map());
  }

  /** The way the reads of a creature are asked in: the one chosen, or none. */
  chosen(id: string): MoveMode {
    return this.picked().get(id) ?? MoveMode.UNSPECIFIED;
  }

  /** The server refused the way chosen: forgotten, so the next read asks with none. */
  drop(id: string): void {
    const rest = new Map(this.picked());
    if (rest.delete(id)) {
      this.picked.set(rest);
    }
  }

  /** The way a move of the creature is sent with: the one chosen, else the one the answer opened on. */
  sent(id: string): MoveMode {
    return this.chosen(id) || (this.read(id)?.ways()?.mode ?? MoveMode.UNSPECIFIED);
  }

  /**
   * A drop on the creature's own square, which moves nothing. Not the master's `plain` one (neither forced nor legendary, so it
   * carries a way) with the other way chosen in the head: that one lands or lifts the creature where it stands.
   */
  dropsInVain(e: Encounter, c: Combatant, on: Square, plain: boolean): boolean {
    if (!c.placed || c.col !== on.col || c.row !== on.row) {
      return false;
    }
    const way = this.chosen(c.id);
    const turnsOver = way !== MoveMode.UNSPECIFIED && (way === MoveMode.FLY) !== c.airborne;
    return !(turnsOver && plain && this.ctx.isMaster() && headFlyer(e, c));
  }

  /** The way a jump is sent with: a jump is on foot, it never carries "Voando". */
  onFoot(id: string): MoveMode {
    const way = this.sent(id);
    return way === MoveMode.FLY ? MoveMode.UNSPECIFIED : way;
  }

  /** Reads a creature's options in a way; one the server refuses is dropped. */
  load(
    state: MoveOptionsState,
    encounterId: string,
    id: string,
    mode: MoveMode,
    jump?: { readonly runningStart: boolean },
  ): void {
    void state
      .load(this.ctx.api, this.ctx.campaignId(), encounterId, id, jump, mode)
      .then((refused) => refused && this.drop(id));
  }

  /** "A pé ou voando" on the "Mover" page. */
  setMover(mode: MoveMode): void {
    this.choose(this.ctx.mover()?.id, mode);
  }

  /** The same, in the head of the master's map: how that creature's next drags are paid. */
  setMaster(id: string, mode: MoveMode): void {
    this.choose(id, mode);
  }

  private choose(id: string | undefined, mode: MoveMode): void {
    if (!id) {
      return;
    }
    this.picked.update((all) => new Map(all).set(id, mode));
    if (mode === MoveMode.FLY) {
      this.ctx.noJump();
    }
  }

  private readExtras(
    encounterId: string,
    ids: readonly string[],
    modes: readonly MoveMode[],
  ): void {
    const held = this.extras();
    const next = new Map(ids.map((id) => [id, held.get(id) ?? new MoveOptionsState()]));
    this.extras.set(next);
    ids.forEach((id, i) => this.load(next.get(id)!, encounterId, id, modes[i]));
  }

  /** The state that holds what was last read for a creature, if any did. */
  private read(id: string): MoveOptionsState | null {
    if (this.ctx.options.ways()?.combatantId === id) {
      return this.ctx.options;
    }
    const extra = this.extras().get(id);
    return extra?.ways()?.combatantId === id ? extra : null;
  }

  private choiceOf(id: string | undefined): WayChoice | null {
    const state = id ? this.read(id) : null;
    const read = state?.ways();
    if (!state || !read) {
      return null;
    }
    const known = !state.failed();
    return {
      selected: this.chosen(read.combatantId) || read.mode,
      walkDft: known ? read.walkDft : null,
      flyDft: known ? read.flyDft : null,
      takeOffBlocked: read.takeOffBlocked,
    };
  }
}
