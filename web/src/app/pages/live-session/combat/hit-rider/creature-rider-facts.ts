import { signal, untracked } from '@angular/core';

import { HitRiderKind, type HitRiderOffer } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { Ability } from '../../../../../gen/meurpg/rules/v1/rules_pb';
import { combatErrorMessage } from '../../../../core/combat/combat-errors';
import { riderOwnerKey } from '../../../../core/content/catalog';
import { abilityName } from '../../../../core/content/feat-text';
import type { CreaturesClient } from '../../../../core/creatures/creatures-client';
import { CREATURE_SIZES } from '../../../../core/creatures/creature-types';
import { dcLabel } from '../../../../core/format/save-dc';

/**
 * What the attacker's stat block says of each creature rider (by the offer's id): the save's ability, which the offer does
 * not carry, the SRD's text of the action and the size limit. Kept in memory.
 */
export class CreatureRiderFacts {
  private readonly creatures: CreaturesClient;
  private readonly saves = signal<ReadonlyMap<string, { ability: string; damage: boolean }>>(
    new Map(),
  );
  private readonly texts = signal<
    ReadonlyMap<string, { text: string; maxSize: string; restrains: boolean }>
  >(new Map());
  /** Why the stat block could not be read (the offer still reads, without the save's ability and the SRD text). */
  readonly error = signal('');
  private readonly asked = new Set<string>();

  constructor(creatures: CreaturesClient) {
    this.creatures = creatures;
  }

  /** Reads the stat block of each creature offer once; one that failed is asked again on the next call. */
  read(campaignId: string, offers: readonly HitRiderOffer[]) {
    if (offers.length === 0) {
      untracked(() => this.error.set('')); // no offer, no failure to tell
    }
    for (const o of offers.filter((x) => x.kind === HitRiderKind.CREATURE)) {
      const key = riderOwnerKey(o.actionKey); // an NPC, a character's creature or a druid's form
      if (!campaignId || !key || this.asked.has(o.id)) {
        continue;
      }
      this.asked.add(o.id);
      this.creatures.statBlock(campaignId, key).then(
        (block) => {
          this.error.set('');
          const action = block?.actions.find((a) => a.key === o.actionKey);
          const save = action?.save;
          const hold = action?.hitCondition;
          if (action && (action.text || hold)) {
            this.texts.update((m) =>
              new Map(m).set(o.id, {
                text: action.text,
                maxSize: hold?.maxSize ?? '',
                restrains: hold?.restrained ?? false,
              }),
            );
          }
          if (save) {
            const ability = save.ability === Ability.UNSPECIFIED ? '' : abilityName(save.ability);
            const damage = save.damage.length > 0;
            this.saves.update((m) => new Map(m).set(o.id, { ability, damage }));
          }
        },
        (err: unknown) => {
          // The offer reads without the ability; the next change of the offers or the combatants asks again.
          this.asked.delete(o.id);
          this.error.set(combatErrorMessage(err, 'ler a ficha da criatura'));
        },
      );
    }
  }

  /** "Pedir teste de resistência de Brisa (CD 10, Constituição)" or "Agarrar (CD de fuga 12)", and what a failure gives. */
  line(o: HitRiderOffer, target: string): string {
    if (o.escapeDc > 0) {
      const condition = o.conditionNamePt
        ? `: ${target} fica ${o.conditionNamePt.toLowerCase()}${this.texts().get(o.id)?.restrains ? ' e impedido' : ''}`
        : '';
      return `Agarrar (CD de fuga ${o.escapeDc})${condition}`;
    }
    const save = this.saves().get(o.id);
    const detail = [dcLabel(o.saveDc), save?.ability].filter(Boolean).join(', ');
    const fail = o.conditionNamePt || o.effectTextPt || (save?.damage ? 'dano extra' : '');
    return `Pedir teste de resistência de ${target}${detail ? ` (${detail})` : ''}${fail ? `. Se falhar: ${fail}` : ''}`;
  }

  /** The SRD's text of the action, the master's reminder of the exceptions the plan does not hold (the creature types, the sizes). */
  srdText(o: HitRiderOffer): string {
    return this.texts().get(o.id)?.text ?? '';
  }

  /** "Só criaturas até Grande" when the stat block sets the biggest size the effect holds. */
  sizeLimit(o: HitRiderOffer): string {
    const max = (this.texts().get(o.id)?.maxSize ?? '').toLowerCase();
    const size = CREATURE_SIZES.find((z) => z.value === max);
    return size ? `Só criaturas até ${size.label.toLowerCase()}` : '';
  }
}
