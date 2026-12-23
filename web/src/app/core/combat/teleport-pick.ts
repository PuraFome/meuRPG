import type { Combatant } from '../../../gen/meurpg/play/v1/combat_pb';
import type { MapLayers } from '../maps/layers';
import { Sight, type Vision } from '../maps/vision';
import { metersFixed } from '../units';
import type { Square } from './combat-grid';
import { blockSquares, freeForLanding, heldSquares, spaceSide } from './space';
import { rangeFt } from './spell-area';

/** What a player is told of a square the teleport cannot use: the same words as the server's refusal. */
export const TOO_FAR_TEXT = 'Longe demais';
export const UNAVAILABLE_TEXT = 'Esse espaço não está disponível';

/** Tenths of a foot in a foot: the ring of the map takes the reach in tenths. */
export const DFT_PER_FOOT = 10;

/** Whether a square can be picked: yes, beyond the spell's reach, or taken/seen-not (the server says no for either). */
export type Verdict = 'ok' | 'far' | 'unavailable';

/** What the picker knows of the map and of who is on it. */
export interface TeleportScene {
  readonly caster: Square | null;
  readonly reachFt: number;
  /** The master picks anywhere: the server says if the square cannot be used. */
  readonly master: boolean;
  readonly casterId: string;
  readonly combatants: readonly Combatant[];
  readonly layers: MapLayers | null;
  /** A player's fog: only a square they see can be picked. */
  readonly fog: Vision | null;
  readonly columns: number;
  readonly rows: number;
}

const SEEN_NOW: ReadonlySet<number> = new Set([Sight.Grey, Sight.Dim, Sight.Bright]);

/** The square's key in the fog's states: row-major. */
function keyOf(s: Square, columns: number): number {
  return s.row * columns + s.col;
}

/** The squares the caster holds, which the range is measured from as the server does: its mount's for a rider, fewer
 * while it squeezes. */
export function casterSpace(scene: TeleportScene): readonly Square[] {
  const me = scene.combatants.find((c) => c.id === scene.casterId);
  const mount = me?.mountedOnId
    ? scene.combatants.find((c) => c.id === me.mountedOnId && c.placed)
    : undefined;
  const body = mount ?? me;
  if (body?.placed) {
    return heldSquares(body);
  }
  return scene.caster ? [scene.caster] : [];
}

/** How far a square is from the nearest of the squares held, in feet. */
export function rangeFromSpace(held: readonly Square[], to: Square): number {
  return Math.min(...held.map((s) => rangeFt(s, to)));
}

/** The judge of a square (the top left of the space the caster would take), with the walls read once. */
export function teleportJudge(scene: TeleportScene): (square: Square) => Verdict {
  const { columns, rows, fog } = scene;
  const mover = scene.combatants.find((c) => c.id === scene.casterId) ?? {
    id: scene.casterId,
    spaceSquares: 0,
    riderId: '',
  };
  const held = casterSpace(scene);
  const free = freeForLanding({
    mover,
    columns,
    rows,
    layers: scene.layers,
    combatants: scene.combatants,
  });
  const unseen = (s: Square) =>
    !!fog?.fogEnabled && !SEEN_NOW.has(fog.states[keyOf(s, columns)] ?? Sight.Unseen);
  return (square) => {
    if (scene.master) {
      return 'ok';
    }
    if (held.length > 0 && rangeFromSpace(held, square) > scene.reachFt) {
      return 'far';
    }
    return free(square) && !blockSquares(square, spaceSide(mover)).some(unseen)
      ? 'ok'
      : 'unavailable';
  };
}

/** Every square of the grid the player can pick, for the tint. Empty for the master, who is not held to any. */
export function pickableSquares(scene: TeleportScene): Square[] {
  if (scene.master) {
    return [];
  }
  const judge = teleportJudge(scene);
  const out: Square[] = [];
  for (let row = 0; row < scene.rows; row++) {
    for (let col = 0; col < scene.columns; col++) {
      if (judge({ col, row }) === 'ok') {
        out.push({ col, row });
      }
    }
  }
  return out;
}

/** The refusal's words, or empty for a square that can be picked. */
export function verdictText(verdict: Verdict): string {
  if (verdict === 'far') {
    return TOO_FAR_TEXT;
  }
  return verdict === 'unavailable' ? UNAVAILABLE_TEXT : '';
}

/** What the live region says of a square: where it is, how far, and whether it can be picked. */
export function squareSpoken(
  square: Square,
  from: readonly Square[] | null,
  verdict: Verdict,
): string {
  const place = `Coluna ${square.col + 1}, linha ${square.row + 1}`;
  const far = from?.length ? `, a ${metersFixed(rangeFromSpace(from, square))}` : '';
  return verdict === 'ok'
    ? `${place}${far}. Escolhido.`
    : `${place}${far}. ${verdictText(verdict)}.`;
}
