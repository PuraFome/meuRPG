import { type Signal, computed } from '@angular/core';
import { create } from '@bufbuild/protobuf';

import {
  type Combatant,
  type GetMoveOptionsResponse,
  MoveMode,
  ReachableSquareSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import type { Square } from '../../../../core/combat/combat-grid';
import { type SquareVerdict } from '../../../../core/combat/move-plan';
import { type WayChoice, wayWord } from '../../../../core/combat/move-ways';
import { cappedMovement } from './move-page-view';

/** What the page knows that the choice between walking and flying changes. */
export interface PageWaysInputs {
  readonly ways: Signal<WayChoice | null>;
  /** Only looking: the choice is not shown. */
  readonly hidden: Signal<boolean>;
  /** The readied move released, if any. The master's page of one gets names only: the server's numbers are the turn's. */
  readonly release: Signal<{ readonly master: boolean } | null>;
  readonly options: Signal<GetMoveOptionsResponse | null>;
  readonly own: Signal<Combatant | null>;
}

/** The "Mover" page of a creature that walks and flies (#1229): the choice as it shows, what is left and the landing. */
export class PageWays {
  readonly choice = computed(() => {
    const ways = this.i.hidden() ? null : this.i.ways();
    return ways && this.i.release()?.master ? { ...ways, walkDft: null, flyDft: null } : ways;
  });
  /** The way shown was not read: no number of another way stands for it. */
  readonly unread = computed(() => {
    const choice = this.choice();
    if (!choice || this.i.release() || this.i.options()) {
      return false;
    }
    return (choice.selected === MoveMode.FLY ? choice.flyDft : choice.walkDft) === null;
  });
  readonly flying = computed(() => this.choice()?.selected === MoveMode.FLY);
  readonly word = computed(() => {
    const choice = this.choice();
    return choice ? wayWord(choice.selected) : '';
  });

  constructor(private readonly i: PageWaysInputs) {}

  /** The most a jump can be: its limit, and no more than what is left, when that was read. */
  cap(limit: number, left: number): number {
    return this.unread() ? limit : Math.min(limit, left);
  }

  /**
   * What is left to move: the server's answer for this origin, but never more than the combatant's live movement (after a move
   * the options are the old ones until fetched again). A readied move's budget is the server's own.
   */
  left(): number {
    if (this.i.release()) {
      return this.i.options()?.movementLeftDft ?? 0;
    }
    if (this.unread()) {
      return 0;
    }
    const choice = this.choice();
    const side = choice?.selected === MoveMode.FLY ? choice.flyDft : choice?.walkDft;
    return cappedMovement(
      this.i.options()?.movementLeftDft ?? side ?? undefined,
      this.i.own()?.movementLeftDft,
    );
  }

  /** "A pé" chosen by a creature in the air: its own square lands it, at no cost. */
  landingVerdict(to: Square, at: Square, left: number, jumping: boolean): SquareVerdict | null {
    const lands = this.choice()?.selected === MoveMode.WALK && !!this.i.own()?.airborne && !jumping;
    if (!lands || to.col !== at.col || to.row !== at.row) {
      return null;
    }
    if (this.unread()) {
      return { kind: 'unknown' };
    }
    return { kind: 'ok', square: create(ReachableSquareSchema, { ...at, leftAfterDft: left }) };
  }
}
