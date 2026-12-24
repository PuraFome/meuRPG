import { cantripAddsLine } from '../../../../core/combat/cantrip-line';
import { cantripNames } from '../../../../core/combat/second-creature';
import { spacedDice } from '../../../../core/combat/combat-options';
import { joinDots } from '../../../../core/format/text';
import type { AttackSheetData } from './attack-sheet-types';

/** What the head of the attack sheet is made from. */
export interface Heading {
  /** The sheet was opened at the sum the master's take-out asks again (#835): it says so instead of "Atacar com". */
  readonly again: boolean;
  readonly typing: boolean;
  readonly name: string;
  readonly detail: string;
  readonly target: string;
  readonly data: AttackSheetData;
}

export function headingTitle(h: Heading): string {
  if (h.again) {
    return 'Digitar o dano de novo';
  }
  if (h.typing) {
    return 'Digite o resultado do dado';
  }
  if (h.data.opportunity) {
    return `Ataque de oportunidade\u00a0· ${h.name}`;
  }
  const name = h.data.attack.castSpellKey ? cantripNames(h.name).spell : h.name;
  return h.data.legendary?.title ?? `Atacar com ${name}`;
}

/** An opportunity attack names who attacks and what it costs; the numbers of the weapon are on the list. */
export function headingSubtitle(h: Heading): string {
  const who = h.data.state.encounter()?.combatants.find((c) => c.id === h.data.attackerId)?.label;
  if (h.again) {
    return [who, `${h.name} no ${h.target}`].filter(Boolean).join(' · ');
  }
  if (h.typing) {
    return `${h.name} contra ${h.target} · Rodada ${h.data.round}`;
  }
  if (h.data.opportunity) {
    return who ? `${who} · gasta a sua reação` : 'Gasta a sua reação';
  }
  if (h.data.attackerGone) {
    return `Em ${h.target}`;
  }
  if (h.data.legendary) {
    return h.data.legendary.subtitle;
  }
  return h.data.attack.castSpellKey ? cantripLine(who ?? '', h) : h.detail;
}

/** "Brisa · com Adaga · +6 · 1d4 + 3 perfurante · Truque · +1d8 trovejante no acerto": a cantrip made with a weapon, the spell
 * being in the title; the end is what it adds (#868). */
function cantripLine(who: string, h: Heading): string {
  const a = h.data.attack;
  const bonus = `${a.attackBonus < 0 ? '−' : '+'}${Math.abs(a.attackBonus)}`;
  const weapon = cantripNames(h.name).weapon;
  const damage = `${spacedDice(a.damage)} ${a.damageTypePt}`;
  const line = [who, weapon && `com ${weapon}`, bonus, damage].filter(Boolean).join(' · ');
  return joinDots([line, cantripAddsLine(a)]);
}
