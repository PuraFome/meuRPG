import type { MapLayers } from '../maps/layers';
import type { Square } from './combat-grid';

/** What opens a closed door, in words. It never speaks of a lock: a player's layers draw a locked door as a closed one. */
export const CLOSED_DOOR_HINT = 'Porta fechada: ande até ela para abrir.';

// 2 is a closed door (`DoorState`).
const closedDoors = (layers: MapLayers | null | undefined) =>
  (layers?.doors ?? []).filter((d) => d.state === 2);

/** Whether a closed door the viewer knows is on one of `squares`. */
export function closedDoorAmong(layers: MapLayers | null, squares: readonly Square[]): boolean {
  return closedDoors(layers).some((d) => squares.some((s) => s.col === d.col && s.row === d.row));
}

/** Whether a closed door the viewer knows is on a square around one of those a creature holds. */
export function closedDoorBeside(layers: MapLayers | null, held: readonly Square[]): boolean {
  return closedDoors(layers).some((d) =>
    held.some((s) => Math.max(Math.abs(s.col - d.col), Math.abs(s.row - d.row)) === 1),
  );
}
