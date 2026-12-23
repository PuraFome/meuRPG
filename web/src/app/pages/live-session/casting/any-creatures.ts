import { inject, signal } from '@angular/core';

import type { CastingSpell } from '../../../../gen/meurpg/play/v1/casting_pb';
import { anyNumberOfCreatures } from '../../../core/combat/cast-flow';
import { SpellCatalog } from '../../../core/combat/spell-catalog';

/**
 * Whether the spell picked outside a combat is for several creatures with no count, which its details say. Only a spell
 * with no maximum may be one: an area with none stays as it is. Made in the component's injection context.
 */
export function anyCreaturesReader(campaignId: string) {
  const catalog = inject(SpellCatalog);
  const any = signal(false);
  let last: CastingSpell | null = null;
  return {
    any: any.asReadonly(),
    async read(spell: CastingSpell | null): Promise<void> {
      last = spell;
      any.set(false);
      if (!spell || spell.casterOnly || spell.maxTargets > 0) {
        return;
      }
      const details = await catalog.details(campaignId, spell.spell?.key ?? '');
      if (last === spell) {
        any.set(anyNumberOfCreatures(details));
      }
    },
  };
}
