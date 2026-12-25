import { spellKind } from '../../../core/combat/cast-flow';
import type { CombatState } from '../../../core/combat/combat-state';
import type { SpellCatalog } from '../../../core/combat/spell-catalog';

/** Says in `state` that the readied spell `key` rolls to hit, when it does: a cantrip made with a weapon
 * ("<spell>@<weapon>") always does, any other by what the rules say of it. */
export async function readAttackSpell(
  catalog: Pick<SpellCatalog, 'details'>,
  state: CombatState,
  campaignId: string,
  key: string,
): Promise<void> {
  if (key.includes('@') || spellKind(key, await catalog.details(campaignId, key)) === 'attack') {
    state.readiedAttackSpell.set(key);
  }
}
