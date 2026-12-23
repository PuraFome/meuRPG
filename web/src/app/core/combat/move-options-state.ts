import { signal } from '@angular/core';
import { Code, ConnectError } from '@connectrpc/connect';

import { type GetMoveOptionsResponse, MoveMode } from '../../../gen/meurpg/play/v1/combat_pb';
import type { CombatClient } from './combat-client';

const REFUSALS: readonly Code[] = [Code.FailedPrecondition, Code.InvalidArgument];

/**
 * Where one combatant can go (`GetMoveOptions`), as the page last read it: the
 * player's own on their turn, or any combatant for the master's "Mostrar o
 * alcance". Asked again whenever the combat changes; a slow answer that arrives
 * after a newer question is dropped, so the page never draws an older circle.
 */
export class MoveOptionsState {
  readonly data = signal<GetMoveOptionsResponse | null>(null);
  /** The read failed (the page says so): not a reason to block the move, the server still decides. */
  readonly failed = signal(false);
  /** The choice between walking and flying, when the server offers one (`mode_choice`). It stays while the other way is read,
   * so the control keeps its numbers and the focus; another combatant's is dropped. */
  readonly ways = signal<ReadWays | null>(null);
  private asked = 0;
  private subject = '';

  /** `true` when the server refused the way asked (the creature fell prone since): the caller drops the choice and reads
   * again with none. Any other failure keeps it.
   *
   * `jump` asks for the squares of a long jump instead of a walk's (and its opportunity-attack warning): the answer for one is never read as the other. */
  async load(
    api: Pick<CombatClient, 'moves'>,
    campaignId: string,
    encounterId: string,
    combatantId: string,
    jump?: { readonly runningStart: boolean },
    mode = MoveMode.UNSPECIFIED,
  ): Promise<boolean> {
    const mine = ++this.asked;
    if (this.ways() && this.ways()?.combatantId !== combatantId) {
      this.ways.set(null);
    }
    // Another combatant's circle (or a walk's for a jump) is never drawn while the answer comes.
    const way = mode ? `:${mode}` : '';
    const subject = jump
      ? `${combatantId}:jump:${jump.runningStart}${way}`
      : `${combatantId}${way}`;
    if (this.subject !== subject) {
      this.subject = subject;
      this.data.set(null);
      this.failed.set(false);
    }
    try {
      const res = await (mode
        ? api.moves.moveOptions(campaignId, encounterId, combatantId, jump, mode)
        : api.moves.moveOptions(campaignId, encounterId, combatantId, jump));
      if (mine === this.asked) {
        this.data.set(res);
        this.failed.set(false);
        this.ways.set(
          res.modeChoice
            ? {
                combatantId,
                mode: res.mode,
                walkDft: res.walkLeftDft,
                flyDft: res.flyLeftDft,
                takeOffBlocked: res.takeOffBlocked,
              }
            : null,
        );
      }
    } catch (err) {
      // The last good answer stays: the page draws it, and the server still judges the move.
      if (mine === this.asked) {
        this.failed.set(true);
        return !!mode && REFUSALS.includes(ConnectError.from(err).code);
      }
    }
    return false;
  }

  clear(): void {
    this.asked++;
    this.subject = '';
    this.data.set(null);
    this.failed.set(false);
    this.ways.set(null);
  }
}

/** The choice as the last answer for a combatant said it. */
export interface ReadWays {
  readonly combatantId: string;
  readonly mode: MoveMode;
  readonly walkDft: number;
  readonly flyDft: number;
  readonly takeOffBlocked: boolean;
}
