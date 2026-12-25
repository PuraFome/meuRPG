import type { VitalsVm } from '../../../core/play/live-session.types';
import { slotLevelLabel, usedWords } from '../../../core/play/vitals';
import { dieName } from '../../../core/resources/hit-dice-text';

/** A character and the lines of what a rest changed, as they were before it; no lines for somebody it did not touch. */
export interface RestBeforeRow {
  readonly characterId: string;
  readonly name: string;
  readonly lines: readonly string[];
}

/** Hit points, the beast's and the temporary ones, as "Ajustar" lists them. */
function pointLines(was: VitalsVm, is: VitalsVm): string[] {
  const lines: string[] = [];
  if (was.hitPointsCurrent !== is.hitPointsCurrent) {
    lines.push(`Pontos de vida ${was.hitPointsCurrent} de ${was.hitPointsMax}`);
  }
  const beast = was.wildShape;
  if (beast && beast.hitPointsCurrent !== is.wildShape?.hitPointsCurrent) {
    lines.push(
      `PV da fera: ${beast.beastNamePt} ${beast.hitPointsCurrent} de ${beast.hitPointsMax}`,
    );
  }
  if (was.hitPointsTemporary > 0 && was.hitPointsTemporary !== is.hitPointsTemporary) {
    lines.push(`PV temporários ${was.hitPointsTemporary}`);
  }
  return lines;
}

/** The spell slots by level, then the pact slots. */
function slotLines(was: VitalsVm, is: VitalsVm): string[] {
  const lines = was.spellSlots
    .filter((s) => s.used !== (is.spellSlots.find((o) => o.level === s.level)?.used ?? 0))
    .map((s) => `Espaços de ${slotLevelLabel(s.level)} ${usedWords(s.used, s.total)}`);
  const pact = was.pactSlots;
  if (pact && pact.used !== (is.pactSlots?.used ?? 0)) {
    lines.push(`Espaços de pacto ${usedWords(pact.used, pact.total)}`);
  }
  return lines;
}

/** The hit dice, with the size when there are several. */
function diceLines(was: VitalsVm, is: VitalsVm): string[] {
  const manySizes = was.hitDiceSizes.length > 1;
  return was.hitDiceSizes
    .filter((d) => d.used !== (is.hitDiceSizes.find((o) => o.faces === d.faces)?.used ?? 0))
    .map((d) => {
      const name = manySizes ? `Dados de vida ${dieName(d.faces)}` : 'Dados de vida';
      return `${name} ${usedWords(d.used, d.total)}`;
    });
}

/** Each limited use, by its name. */
function resourceLines(was: VitalsVm, is: VitalsVm): string[] {
  return (was.resources ?? [])
    .filter((r) => r.total > 0)
    .filter((r) => r.used !== (is.resources?.find((o) => o.key === r.key)?.used ?? 0))
    .map((r) => `${r.namePt || 'Recurso'} ${usedWords(r.used, r.total)}`);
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
