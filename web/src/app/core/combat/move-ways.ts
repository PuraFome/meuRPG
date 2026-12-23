import { MoveMode } from '../../../gen/meurpg/play/v1/combat_pb';
import type { Segment } from '../../shared/segmented/segmented';
import { metersFixed } from '../units';

/**
 * "A pé" or "Voando" (#1229), on a map: a creature the server says may choose (`GetMoveOptions.mode_choice`) picks the way of
 * each move. Every number and permission is the server's; choosing changes nothing until a move is sent with the same way.
 */

export type WayValue = 'walk' | 'fly';

/** What the screen shows of the choice. */
export interface WayChoice {
  readonly selected: MoveMode;
  /** What is left under each way, in tenths of a foot; `null` while the reach cannot be read. */
  readonly walkDft: number | null;
  readonly flyDft: number | null;
  /** A player's prone creature on the ground may not take off (`take_off_blocked`; never for the master). */
  readonly takeOffBlocked: boolean;
}

export const wayValue = (mode: MoveMode): WayValue => (mode === MoveMode.FLY ? 'fly' : 'walk');

export const wayMode = (value: WayValue): MoveMode =>
  value === 'fly' ? MoveMode.FLY : MoveMode.WALK;

/** The word the cost card says for the way: "Voando. Depois restam 3,0 m." */
export const wayWord = (mode: MoveMode): string => (mode === MoveMode.FLY ? 'Voando.' : 'A pé.');

/** "A pé · 0,0 m" and "Voando · 7,5 m"; the names alone while the numbers are not read. */
export function waySegments(w: WayChoice): readonly Segment<WayValue>[] {
  const label = (name: string, dft: number | null) =>
    dft === null ? name : `${name} · ${metersFixed(dft / 10)}`;
  return [
    { value: 'walk', label: label('A pé', w.walkDft), icon: 'directions_walk' },
    {
      value: 'fly',
      label: label('Voando', w.flyDft),
      icon: 'raven',
      disabled: w.takeOffBlocked,
    },
  ];
}
