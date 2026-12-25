import type { VitalsVm } from '../../../core/play/live-session.types';
import {
  HIT_POINTS_LABEL,
  PACT_SLOTS_LABEL,
  TEMPORARY_HIT_POINTS_LABEL,
  beastHitPointsLabel,
  hitDiceLabel,
  resourceName,
  spellSlotsLabel,
  usedWords,
} from '../../../core/play/vitals';

/** A character and the lines of what a rest changed, as they were before it; no lines for somebody it did not touch. */
export interface RestBeforeRow {
  readonly characterId: string;
  readonly name: string;
  readonly lines: readonly string[];
}

/** Whether a count differs from the one after the rest: used, or the total it is out of. */
function moved(
  was: { readonly used: number; readonly total: number },
  is: { readonly used: number; readonly total: number } | null | undefined,
): boolean {
  return was.used !== (is?.used ?? 0) || was.total !== (is?.total ?? 0);
}

/** Hit points, the beast's and the temporary ones, as "Ajustar" lists them. */
function pointLines(was: VitalsVm, is: VitalsVm): string[] {
  const lines: string[] = [];
  if (was.hitPointsCurrent !== is.hitPointsCurrent || was.hitPointsMax !== is.hitPointsMax) {
    lines.push(`${HIT_POINTS_LABEL} ${was.hitPointsCurrent} de ${was.hitPointsMax}`);
  }
  const beast = was.wildShape;
  if (
    beast &&
    (beast.hitPointsCurrent !== is.wildShape?.hitPointsCurrent ||
      beast.hitPointsMax !== is.wildShape?.hitPointsMax)
  ) {
    lines.push(
      `${beastHitPointsLabel(beast.beastNamePt)} ${beast.hitPointsCurrent} de ${beast.hitPointsMax}`,
    );
  }
  if (was.hitPointsTemporary > 0 && was.hitPointsTemporary !== is.hitPointsTemporary) {
    lines.push(`${TEMPORARY_HIT_POINTS_LABEL} ${was.hitPointsTemporary}`);
  }
  return lines;
}

/** The spell slots by level, then the pact slots. */
function slotLines(was: VitalsVm, is: VitalsVm): string[] {
  const lines = was.spellSlots
    .filter((s) =>
      moved(
        s,
        is.spellSlots.find((o) => o.level === s.level),
      ),
    )
    .map((s) => `${spellSlotsLabel(s.level)} ${usedWords(s.used, s.total)}`);
  const pact = was.pactSlots;
  if (pact && moved(pact, is.pactSlots)) {
    lines.push(`${PACT_SLOTS_LABEL} ${usedWords(pact.used, pact.total)}`);
  }
  return lines;
}

/** The hit dice, with the size when there are several. */
function diceLines(was: VitalsVm, is: VitalsVm): string[] {
  const manySizes = was.hitDiceSizes.length > 1;
  return was.hitDiceSizes
    .filter((d) =>
      moved(
        d,
        is.hitDiceSizes.find((o) => o.faces === d.faces),
      ),
    )
    .map((d) => `${hitDiceLabel(d.faces, manySizes)} ${usedWords(d.used, d.total)}`);
}

/** Each limited use, by its name. */
function resourceLines(was: VitalsVm, is: VitalsVm): string[] {
  return (was.resources ?? [])
    .filter((r) => r.total > 0)
    .filter((r) =>
      moved(
        r,
        is.resources?.find((o) => o.key === r.key),
      ),
    )
    .map((r) => `${resourceName(r.namePt)} ${usedWords(r.used, r.total)}`);
}

/** The numbers that changed, in the words and the order of "Ajustar", which is where the master types them back. */
function changedLines(was: VitalsVm, is: VitalsVm): string[] {
  return [pointLines, slotLines, diceLines, resourceLines].flatMap((part) => part(was, is));
}

/**
 * "Como estava antes": the party as it was when the rest was taken, against what `TakeRest` answered (only the characters it
 * touched). One row for each character of `before`, empty when the rest changed nobody.
 */
export function restChanges(
  before: readonly VitalsVm[],
  after: readonly VitalsVm[],
): readonly RestBeforeRow[] {
  const rows = before.map((was) => {
    const is = after.find((v) => v.characterId === was.characterId);
    return { characterId: was.characterId, name: was.name, lines: is ? changedLines(was, is) : [] };
  });
  return rows.some((r) => r.lines.length > 0) ? rows : [];
}
