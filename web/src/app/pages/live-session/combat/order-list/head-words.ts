import type { Combatant } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { conditionTags } from '../../../../core/combat/conditions';
import { combatPool } from '../../../../core/combat/form-pool';
import { laterSaid } from '../../../../core/combat/initiative-fix';
import { squeezedLabel } from '../../../../core/combat/squeezed-label';
import { SURPRISED_MARK } from '../../../../core/combat/surprise';
import { labelTags } from '../../../../core/effects/effects';
import { stateChip } from '../combatant-tags/state-text';
import { rowState } from './row-words';

/** The conditions a row draws under its head. The cover is said in the line under the name; "Aliado" is a side, shown apart. */
export function rowTags(c: Combatant): string[] {
  return labelTags(conditionTags(c), c.effectLabels);
}

/** What the row's conditions list says, state by state and then condition by condition. */
export function conditionsSaid(c: Combatant, people: readonly Combatant[]): string[] {
  const squeezed = squeezedLabel(c.effectLabels);
  const names = rowTags(c);
  const marks = squeezed && !names.includes(squeezed) ? [...names, squeezed] : names;
  return [...c.states.map((s) => stateChip(s, people, false).text), ...marks];
}

/** The name of a row's head ("Goblin 1, é a vez, 7 de 7 PV"): who, whether it is their turn, their state and hit points. */
export function headName(
  c: Combatant,
  now: { current: boolean; waits: boolean; surprised: boolean },
): string {
  const pool = combatPool(c);
  return [
    c.label,
    now.current ? 'é a vez' : '',
    now.surprised ? SURPRISED_MARK : '',
    rowState(c),
    now.waits ? 'Falta a iniciativa' : '',
    pool ? `${pool.current} de ${pool.max} PV` : '',
    laterSaid(c),
  ]
    .filter(Boolean)
    .join(', ');
}
