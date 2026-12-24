import { create } from '@bufbuild/protobuf';

import {
  TableEffectAudience,
  TableEffectModifierKind,
  type TableEffect,
  type TableEffectModifier,
  type TableSpellEffect,
  TableSpellEffectSchema,
} from '../../../gen/meurpg/rules/v1/table_content_pb';
import type { EffectDraft, EffectInit } from './effect-draft.types';
import { signed } from '../creatures/creature-format';
import { outsideTheBlock } from './power-attack-limits';
import { rangeMeters } from './effect-range';
import { effectToDraft } from './spell-effect-draft';
import { rowTags } from './spell-effect-tags';

/** The stored effect a draft carries untouched, or `undefined` when the editor's block can show it: the draft's other fields are then
 * the editor's own and the effect is written from them. A power_attack with a number outside the range of its block, a weapon kind that
 * is not one of the three or a filter the block cannot hold is kept exactly as stored: shown read-only, written back untouched, never
 * rewritten into something the block would make of it. A `hit_rider` has no block at all and is always kept. */
export function keptOf(e: TableEffect): TableEffect | undefined {
  return e.type === 'hit_rider' || (e.type === 'power_attack' && outsideTheBlock(e))
    ? e
    : undefined;
}

/** What a kept effect sends: the stored effect with only the fields that hold something, as a request carries any effect. */
export function keptToInit(kept: TableEffect): EffectInit {
  const out: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(kept)) {
    const empty =
      key.startsWith('$') ||
      value === '' ||
      value === 0 ||
      value === false ||
      value === undefined ||
      (Array.isArray(value) && value.length === 0);
    if (!empty) {
      out[key] = Array.isArray(value) ? [...(value as unknown[])] : value;
    }
  }
  return out as EffectInit;
}

/** A spell_modifier's bonus damage is a fixed number or dice, never both: what is typed in one clears the other. */
export function oneAmount(d: EffectDraft, name: string): EffectDraft {
  if (d.type !== 'spell_modifier') {
    return d;
  }
  if (name === 'value' && d.value !== '') {
    return { ...d, dice: '', diceSides: 0 };
  }
  const die = (name === 'dice' && d.dice !== '') || (name === 'dice_sides' && d.diceSides !== 0);
  return die ? { ...d, value: '' } : d;
}

/** The numbers of a kept effect, as the lines the editor shows in place of its fields: [label, text]. A closed-list key is
 * shown by `nameOf` (the Portuguese name the menu gives it, the key when it does not know it). */
export function keptLines(
  d: EffectDraft,
  nameOf: (list: string, key: string) => string,
  contentName: (key: string) => string = (key) => key,
): readonly (readonly [string, string])[] {
  const k = d.kept;
  if (!k) {
    return [];
  }
  if (k.type === 'hit_rider') {
    return hitRiderLines(k, nameOf, contentName);
  }
  const lines: [string, string][] = [
    ['Penalidade no ataque', signed(-k.attackPenalty)],
    ['Bônus no dano', signed(k.damageBonus)],
    ['Arma', WEAPON_PT[k.weapon === '' ? 'any' : k.weapon] ?? k.weapon],
  ];
  if (k.weaponProperties.length > 0) {
    lines.push([
      'Propriedades da arma',
      k.weaponProperties.map((p) => nameOf('weapon_properties', p)).join(', '),
    ]);
  }
  lines.push(['Só com arma proficiente', k.onlyProficient ? 'sim' : 'não']);
  if (k.resource !== '') {
    lines.push(['Recurso gasto', k.resource]);
  }
  return lines;
}

/** The lines of a `hit_rider`. */
function hitRiderLines(
  k: TableEffect,
  nameOf: (list: string, key: string) => string,
  contentName: (key: string) => string,
): readonly (readonly [string, string])[] {
  const move = k.forcedMove === 'pull' ? 'puxar' : 'empurrar';
  const what: [string, string][] = k.hitEffect
    ? [
        ['Efeito no alvo', hitEffectText(k.hitEffect, nameOf, contentName)],
        ['Duração', hitEndText(k)],
        ...hitAudienceLines(k.hitEffect),
      ]
    : [['Movimento', `${move} ${rangeMeters(k.forcedMoveFt)} m`]];
  const lines: [string, string][] = [
    ...what,
    ['Ataque', k.line === '' ? 'todo acerto com arma ou golpe desarmado' : contentName(k.line)],
    ['Frequência', k.frequency === 'each_hit' ? 'em todo acerto' : 'uma vez por turno'],
  ];
  if (k.saveAbility !== '') {
    lines.push(
      ['Teste de resistência', nameOf('abilities', k.saveAbility)],
      ['Habilidade da CD', nameOf('abilities', k.ability)],
    );
  }
  const optional: [string, string][] = [
    ['Condição', k.when],
    ['Só enquanto o estado', k.while],
    ['Texto', k.textPt],
  ];
  return [...lines, ...optional.filter(([, text]) => text !== '')];
}

/** What a hit's effect does, in words: its conditions by their names, then its modifiers. */
function hitEffectText(
  effect: TableSpellEffect,
  nameOf: (list: string, key: string) => string,
  contentName: (key: string) => string,
): string {
  return [
    ...effect.conditions.map((c) => nameOf('conditions', c)),
    ...effect.modifiers.map((m) => modifierText(m, contentName)),
  ].join(', ');
}

/** One modifier in words: the card's label of the spell editor (`rowTags`), and its own wording where that has none. */
function modifierText(m: TableEffectModifier, contentName: (key: string) => string): string {
  if (m.kind === TableEffectModifierKind.ATTACK_DISADVANTAGE) {
    return m.exceptSource
      ? 'desvantagem nos ataques contra qualquer um que não seja você'
      : 'desvantagem nos ataques';
  }
  if (m.kind === TableEffectModifierKind.SPEED_ADD) {
    return `deslocamento ${m.value < 0 ? '−' : '+'}${rangeMeters(Math.abs(m.value))} m`;
  }
  const rows = effectToDraft(create(TableSpellEffectSchema, { modifiers: [m] })).rows;
  const tags = rows.flatMap((r) => rowTags(r, contentName));
  // Lower case inside the line, but for a word in capitals ("CA", "PV").
  return tags.length === 0
    ? 'outro modificador'
    : tags.map((t) => t.replace(/^\p{Lu}(?=\p{Ll})/u, (c) => c.toLowerCase())).join(', ');
}

/** Who reads a hit's effect on the board, and the name the players see. */
function hitAudienceLines(effect: TableSpellEffect): [string, string][] {
  const who =
    effect.visibility === TableEffectAudience.PUBLIC ? 'todos' : 'quem o carrega e o mestre';
  const lines: [string, string][] = [['Quem vê o efeito', who]];
  if (effect.playerLabelPt !== '') {
    lines.push(['Nome para os jogadores', effect.playerLabelPt]);
  }
  return lines;
}

/** When a hit's effect ends: at the attacker's next turn or after some rounds. */
function hitEndText(k: TableEffect): string {
  if (k.lasts !== '') {
    const at = k.lasts === 'start_of_holder_turn' ? 'começo' : 'fim';
    return `até o ${at} do seu próximo turno`;
  }
  return k.durationRounds === '1' ? '1 rodada' : `${k.durationRounds} rodadas`;
}

const WEAPON_PT: Readonly<Record<string, string>> = {
  any: 'qualquer',
  melee: 'corpo a corpo',
  ranged: 'à distância',
};

/** The line that says why nothing of a kept effect is editable. */
export const KEPT_NOTE =
  'Este efeito tem valores fora do que o editor aceita, e o editor não muda o que não entende. Ele é salvo como está; só dá para removê-lo.';

/** The same for a `hit_rider`, which the editor has no fields for. */
export const HIT_RIDER_NOTE =
  'O editor não tem campos para este efeito. Ele é salvo como está; só dá para removê-lo.';

/** What the picker draws for a kept effect: its lines and the note, or `null` for an effect the editor writes. */
export function keptView(
  d: EffectDraft,
  menu: { nameOf(list: string, key: string): string },
  catalog?: { nameOf(key: string): string } | null,
) {
  if (!d.kept) {
    return null;
  }
  const note = d.kept.type === 'hit_rider' ? HIT_RIDER_NOTE : KEPT_NOTE;
  return { rows: keptLines(d, (l, k) => menu.nameOf(l, k), catalog?.nameOf), note };
}
