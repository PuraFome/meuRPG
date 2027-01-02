import { hitPointsAfter } from '../../../../core/combat/attack-flow';
import { damagedInForm, type Pool } from '../../../../core/combat/form-pool';
import { article } from '../../../../core/format/article';
import type { VitalsVm } from '../../../../core/play/live-session.types';

export type AdjustMode = 'damage' | 'heal' | 'exact';

/** The hit points the sheet works on, as the combat has them now. */
export interface AdjustPools {
  /** Whose sheet it is. */
  readonly label: string;
  /** Dead: the server changes nothing, so nothing is previewed. */
  readonly dead: boolean;
  /** A player's character: at 0 a damage changes nothing. */
  readonly character: boolean;
  /** The character's own, or the NPC's. */
  readonly own: Pool;
  /** The beast of a druid in a Wild Shape form, whose hit points are the ones corrected; `null` out of one. */
  readonly beast: (Pool & { readonly name: string }) | null;
  readonly temporary: number;
}

/** What is typed: the change of the mode, and the temporary hit points to be. */
export interface AdjustTyped {
  readonly mode: AdjustMode;
  readonly amount: number;
  readonly temporary: number;
}

/** "do Lobo", "da Aranha". */
export function ofBeast(name: string): string {
  return `${article(name) === 'a' ? 'da' : 'do'} ${name}`;
}

const temporaryWords = (n: number) => (n > 0 ? ` · ${n} temporários` : '');

/** What is left of the temporary hit points after a damage: " · 3 temporários", " · sem temporários" when there were
 * some and none is left, nothing when there were none. */
export function temporaryTail(left: number, had: boolean): string {
  return left > 0 || !had ? temporaryWords(left) : ' · sem temporários';
}

/** "Agora: ...", for a sheet that changes no hit points. */
export function nowLine(pools: AdjustPools): string {
  const { own, beast, label } = pools;
  const points = beast
    ? `${beast.name} com ${beast.current} de ${beast.max} PV · ${label} com ${own.current} de ${own.max}`
    : `${own.current} de ${own.max} PV`;
  return `Agora: ${points}${temporaryWords(pools.temporary)}`;
}

/** The temporary hit points the change leaves: the ones typed, or what a damage does not take. */
function temporaryLeft(pools: AdjustPools, typed: AdjustTyped): string {
  const left =
    typed.temporary !== pools.temporary
      ? typed.temporary
      : typed.mode === 'damage'
        ? Math.max(0, pools.temporary - typed.amount)
        : pools.temporary;
  return temporaryTail(left, pools.temporary !== 0);
}

function after(pool: Pool, typed: AdjustTyped, temporary: number): number {
  switch (typed.mode) {
    case 'damage':
      return hitPointsAfter(pool.current, temporary, typed.amount);
    case 'heal':
      return Math.min(pool.max, pool.current + typed.amount);
    default:
      return typed.amount;
  }
}

/** The line under the title once the change is one that moves hit points: "Depois: ...". */
export function afterLine(pools: AdjustPools, typed: AdjustTyped): string {
  const { own, beast, label } = pools;
  if (pools.dead) {
    return nowLine(pools);
  }
  if (pools.character && !beast && typed.mode === 'damage' && own.current === 0) {
    return `Agora: 0 de ${own.max} PV · não soma falha contra a morte`;
  }
  const tail = temporaryLeft(pools, typed);
  if (!beast) {
    return `Depois: ${after(own, typed, pools.temporary)} de ${own.max} PV${tail}`;
  }
  const next =
    typed.mode === 'damage'
      ? damagedInForm(beast.current, own.current, pools.temporary, typed.amount)
      : { beast: after(beast, typed, 0), own: own.current };
  return next.beast === 0
    ? `Depois: a forma de ${beast.name} acaba · ${label} com ${next.own} de ${own.max} PV${tail}`
    : `Depois: ${beast.name} com ${next.beast} de ${beast.max} PV · ${label} com ${next.own} de ${own.max}${tail}`;
}

/** The groups "Ajustar" has for this character, for the sheet's last row: "Espaços, dados de vida e usos". */
export function fullGroups(v: VitalsVm): string {
  const groups = [
    v.spellSlots.length > 0 || v.pactSlots ? 'espaços' : '',
    v.hitDiceSizes.length > 0 ? 'dados de vida' : '',
    (v.resources ?? []).some((r) => r.total > 0) ? 'usos' : '',
  ].filter(Boolean);
  const words = [groups.slice(0, -1).join(', '), groups.at(-1)].filter(Boolean).join(' e ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}
