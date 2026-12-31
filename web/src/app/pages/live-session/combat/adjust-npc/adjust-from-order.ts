import { type Encounter, EncounterStatus } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { isPlayer } from '../../../../core/combat/combat-view';
import type { VitalsVm } from '../../../../core/play/live-session.types';
import type { AdjustNpcData } from './adjust-npc';

/** "Dano/Cura" on a character's row: in a running combat the hit points' sheet, from which "Ajustar" opens; elsewhere
 * "Ajustar" itself. A character with no vitals row opens nothing. */
export function adjustFromOrder(
  characterId: string,
  encounter: Encounter | null,
  vitals: () => readonly VitalsVm[],
  sheets: {
    adjustNpc(id: string, full: Pick<AdjustNpcData, 'vitals' | 'openFull'>): void;
  },
  full: (v: VitalsVm) => void,
): void {
  const find = () => vitals().find((x) => x.characterId === characterId);
  const v = find();
  if (!v) {
    return;
  }
  const c = encounter?.combatants.find((x) => x.characterId === characterId && isPlayer(x));
  if (encounter?.status !== EncounterStatus.ACTIVE || c?.hitPointsMax === undefined) {
    full(v);
    return;
  }
  // Read again: the vitals may have moved while the sheet was open.
  sheets.adjustNpc(c.id, { vitals: v, openFull: () => full(find() ?? v) });
}
