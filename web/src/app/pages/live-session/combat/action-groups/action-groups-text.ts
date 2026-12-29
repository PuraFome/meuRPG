import {
  FeatureTriggerKind,
  type ActionOption,
  type Attack,
} from '../../../../../gen/meurpg/rules/v1/rules_pb';
import type { ActionTabId, ActionTabItem } from '../../../../core/combat/action-tabs';
import { GRAPPLE_DETAIL, SHOVE_DETAIL } from '../../../../core/combat/contest-view';
import {
  ContestAttackOptionKind,
  type ContestAttackOption,
} from '../../../../../gen/meurpg/play/v1/contest_types_pb';
import { attackDetail, versatileLine } from '../../../../core/combat/combat-options';
import { circleLabel } from '../../../../core/combat/combat-grid';
import { freeText } from '../../../../core/combat/cast-flow';
import type { PactSlotsVm, SlotUsageVm } from '../../../../core/play/resource-usage.types';

/** The lines of an attack row: the stats under the name, and a versatile weapon's second line (board 580-14). */
export const attackLines = {
  detail: (a: Attack) => attackDetail(a),
  versatile: versatileLine,
};

/**
 * Without a map (RN-25) a reaction that waits for the start of a turn is asked only about who is beside its user; one that
 * waits for a move alone is never asked.
 */
export function besideNote(a: ActionOption, theatre: boolean): string {
  if (!theatre || a.triggerKinds.length === 0) {
    return '';
  }
  return a.triggerKinds.includes(FeatureTriggerKind.ENEMY_STARTS_TURN_WITHIN)
    ? 'Sem mapa, o app só pergunta por quem está junto de você; além disso, a mesa decide.'
    : 'Sem mapa, o app não pergunta por este gatilho: a mesa decide.';
}

/** The SRD's own text of a creature's attack, under it (English); a character's attack has none shown. */
export function riderOf(a: Attack): string {
  return a.key.includes('#') ? a.notes : '';
}

/** The standard actions an extra action may be, by the key the server sends. */
export const EXTRA_NAMES: Readonly<Record<string, string>> = {
  dash: 'Disparada',
  disengage: 'Desengajar',
  hide: 'Esconder',
  'use-an-object': 'Usar um objeto',
};

/** The icon beside each tab's words (C4-03, C4-04). */
export const TAB_ICONS: Readonly<Record<ActionTabId, string>> = {
  attacks: 'swords',
  spells: 'auto_fix_high',
  class: 'shield',
  items: 'science',
  other: 'more_horiz',
};

/** The tabs to draw, each with its icon. */
export const tabStrip = (tabs: readonly ActionTabItem[]) =>
  tabs.map((t) => ({ ...t, icon: TAB_ICONS[t.id] }));

/** "1º": the circle as the slots line writes it. */
export const shortCircle = (level: number): string => `${level}º`;

/** The question Fúria asks a Berserker (SRD 5.1, Path of the Berserker, Frenzy). */
export const FRENZY_QUESTION =
  'Entrar em frenesi? Um ataque corpo a corpo como ação bônus em cada turno seguinte; quando a fúria acabar, você ganha 1 nível de exaustão.';

/** The word of the attack list for Agarrar and Empurrar. */
export function specialAttack(o: ContestAttackOption): { name: string; detail: string } {
  return o.kind === ContestAttackOptionKind.SHOVE
    ? { name: 'Empurrar', detail: SHOVE_DETAIL }
    : { name: 'Agarrar', detail: GRAPPLE_DETAIL };
}

/** One row of the slots above the spells: the circle, how many there are and how many are spent. */
export interface SlotRow {
  readonly title: string;
  readonly short: string;
  readonly total: number;
  readonly used: number;
  readonly text: string;
}

/** One row for each circle the character has slots in, then the pact slots. */
export function slotRowsOf(slots: {
  readonly usage: readonly SlotUsageVm[];
  readonly pact: PactSlotsVm | null;
}): SlotRow[] {
  const { usage, pact } = slots;
  const rows = usage
    .filter((u) => u.total > 0)
    .map((u) => ({
      title: circleLabel(u.level),
      short: shortCircle(u.level),
      total: u.total,
      used: u.used,
      text: freeText(u.total - u.used, u.total),
    }));
  if (pact && pact.total > 0) {
    rows.push({
      title: `${circleLabel(pact.slotLevel)} (pacto)`,
      short: `${shortCircle(pact.slotLevel)} pacto`,
      total: pact.total,
      used: pact.used,
      text: freeText(pact.total - pact.used, pact.total),
    });
  }
  return rows;
}
