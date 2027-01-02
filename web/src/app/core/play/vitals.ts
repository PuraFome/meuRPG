import { PartyMemberInfoVm, VitalsVm } from './live-session.types';
import { countsSentence } from '../combat/death-saves';
import { isUnlimited } from '../combat/unlimited-uses';
import { dieName } from '../resources/hit-dice-text';

/**
 * Applies a snapshot (`GetLiveSession`) to what is on screen. The snapshot
 * decides which characters are there (one may have died or left), and for
 * each one the copy with the larger `revision` wins: a `vitals_changed` can
 * arrive before the snapshot answers (play.proto, WatchGameSession).
 */
export function applySnapshot(
  current: readonly VitalsVm[],
  snapshot: readonly VitalsVm[],
): VitalsVm[] {
  const byId = new Map(current.map((v) => [v.characterId, v]));
  return snapshot.map((fresh) => {
    const seen = byId.get(fresh.characterId);
    return seen && seen.revision > fresh.revision ? seen : fresh;
  });
}

/**
 * Applies one `vitals_changed` (or a saved correction): only if its
 * revision is newer than the one on screen, or if it is the same copy
 * without the familiar's sight: the server drops that sight on read when the
 * familiar is dismissed, and nothing bumps the revision. A character not on screen yet
 * (approved during the session) joins the end of the list.
 */
export function applyVitals(current: readonly VitalsVm[], incoming: VitalsVm): VitalsVm[] {
  const index = current.findIndex((v) => v.characterId === incoming.characterId);
  if (index < 0) {
    return [...current, incoming];
  }
  const seen = current[index];
  const sightDropped =
    seen.revision === incoming.revision && !!seen.familiarSight && !incoming.familiarSight;
  // The server spends the owner's attunement window without bumping the revision and sends no event for it: the
  // client that set the attunement says it, at the same revision, and the closing is taken.
  const windowSpent =
    seen.revision === incoming.revision &&
    seen.attunementOpen === true &&
    incoming.attunementOpen === false;
  // The window to prepare spells opens (a long rest that changes no number) and closes (a save) without the revision
  // moving, so at the same revision the newer word is taken both ways; an older revision never wins.
  const prepareMoved =
    seen.revision === incoming.revision && !!seen.prepareOpen !== !!incoming.prepareOpen;
  if (
    seen.revision >= incoming.revision &&
    !sightDropped &&
    !windowSpent &&
    !prepareMoved &&
    !countsMoved(seen, incoming)
  ) {
    return [...current];
  }
  const next = [...current];
  next[index] = incoming;
  return next;
}

/**
 * A death save, a damage at 0 hit points or an undo changes the death save counts alone, and the revision stays: at the
 * same revision other counts are the newer word.
 */
function countsMoved(seen: VitalsVm, incoming: VitalsVm): boolean {
  return (
    seen.revision === incoming.revision &&
    ((seen.deathSuccesses ?? 0) !== (incoming.deathSuccesses ?? 0) ||
      (seen.deathFailures ?? 0) !== (incoming.deathFailures ?? 0))
  );
}

/** The HP bar's fill, 0 to 100. */
export function hitPointsPercent(v: Pick<VitalsVm, 'hitPointsCurrent' | 'hitPointsMax'>): number {
  if (v.hitPointsMax <= 0) {
    return 0;
  }
  return Math.max(0, Math.min(100, (v.hitPointsCurrent / v.hitPointsMax) * 100));
}

/** The successes that stabilize a character, and the failures that leave it dying (SRD 5.1). */
const DEATH_SAVE_GOAL = 3;

export interface HitPointsState {
  readonly label: string;
  readonly tone: 'danger' | 'pending' | 'neutral';
  /** "1 sucesso, 2 falhas", beside "Inconsciente" while the character has marks. */
  readonly counts?: string;
}

/**
 * The word for how a character is, or `null`: at 0 HP "Estável" at three successes, "Morrendo · 3 falhas" at three
 * failures for the master alone, else "Inconsciente" with its death save counts; "Abaixo da metade" when
 * current × 2 < max (a proposal of the design, README-A). A word, never a colour alone.
 */
export function hitPointsState(
  v: Pick<VitalsVm, 'hitPointsCurrent' | 'hitPointsMax' | 'deathSuccesses' | 'deathFailures'>,
  reader: 'master' | 'player',
): HitPointsState | null {
  if (v.hitPointsMax > 0 && v.hitPointsCurrent === 0) {
    const successes = v.deathSuccesses ?? 0;
    const failures = v.deathFailures ?? 0;
    if (successes >= DEATH_SAVE_GOAL) {
      return { label: 'Estável', tone: 'neutral' };
    }
    if (failures >= DEATH_SAVE_GOAL && reader === 'master') {
      return { label: `Morrendo · ${failures} falhas`, tone: 'danger' };
    }
    return {
      label: 'Inconsciente',
      tone: 'danger',
      ...(successes || failures ? { counts: countsSentence(successes, failures) } : {}),
    };
  }
  if (v.hitPointsCurrent * 2 < v.hitPointsMax) {
    return { label: 'Abaixo da metade', tone: 'pending' };
  }
  return null;
}

/** "2 de 4 usados": every count on these screens says "usados" (README-A); "ilimitado" when the uses never run out. */
export function usedWords(used: number, total: number): string {
  return isUnlimited(total) ? 'ilimitado' : `${used} de ${total} usados`;
}

/** The names of the numbers in "Ajustar", which "Como estava antes" uses too, so the master finds each row by its name. */
export const HIT_POINTS_LABEL = 'Pontos de vida';
export const TEMPORARY_HIT_POINTS_LABEL = 'PV temporários';
export const PACT_SLOTS_LABEL = 'Espaços de pacto';

export function beastHitPointsLabel(beastName: string): string {
  return `PV da fera: ${beastName}`;
}

export function spellSlotsLabel(level: number): string {
  return `Espaços de ${slotLevelLabel(level)}`;
}

/** "Dados de vida", or "Dados de vida d10" when the character has dice of several sizes. */
export function hitDiceLabel(faces: number, manySizes: boolean): string {
  return manySizes ? `Dados de vida ${dieName(faces)}` : 'Dados de vida';
}

export function resourceName(namePt: string | undefined): string {
  return namePt || 'Recurso';
}

/** "1º nível". */
/** "1 livre de 4", "0 livres de 2": the slots still free, as the combat
 * screens count them (timeline decision 7). */
export function freeWords(used: number, total: number): string {
  const free = Math.max(0, total - used);
  return `${free} ${free === 1 ? 'livre' : 'livres'} de ${total}`;
}

export function slotLevelLabel(level: number): string {
  return `${level}º nível`;
}

/** The accessible name of a row of slot dots. */
export function slotRowLabel(label: string, used: number, total: number): string {
  return `${label}: ${freeWords(used, total)}`;
}

/** "Mago 3, de Vinicius" under a name in "Grupo" (or "Mago 3, jogador sem
 * nome" when the player chose no display name). */
export function partyRowSub(info: PartyMemberInfoVm | undefined): string {
  if (!info) {
    return '';
  }
  // A player with no display name is not written about: the class alone (a placeholder says nothing).
  const player = info.playerName ? `de ${info.playerName}` : '';
  return [info.classSummary, player].filter(Boolean).join(', ');
}

/** "Ana vê a mudança na hora." in the adjust sheet (only that character's
 * player sees its HP, decision row 28). Without a display name, the
 * sentence names the character instead, which also keeps it free of a
 * gender we don't store. */
export function whoSeesTheChange(playerName: string | null, characterName: string): string {
  return playerName
    ? `${playerName} vê a mudança na hora.`
    : `Quem joga com ${characterName} vê a mudança na hora.`;
}

/** The armor class a panel shows: the sheet's, or the base an effect that lasts gives (Armadura Arcana, 13 + Destreza) when it is better. */
export function betterArmorClass(
  sheet: number | null,
  effectBase: number | undefined,
): number | null {
  if (!effectBase || effectBase <= 0) {
    return sheet;
  }
  return sheet === null ? effectBase : Math.max(sheet, effectBase);
}
