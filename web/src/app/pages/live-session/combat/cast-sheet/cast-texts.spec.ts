import { signal } from '@angular/core';

import { CombatantState } from '../../../../../gen/meurpg/play/v1/combat_pb';
import { CombatState } from '../../../../core/combat/combat-state';
import { combatant, encounter } from '../../../../core/combat/combat-testing';
import type { CastArea } from './cast-area';
import type { CastChoices } from './cast-choices';
import type { CastDamage } from './cast-damage';
import type { CastState } from './cast-state';
import { CastTexts } from './cast-texts';

describe('CastTexts: a result keeps its words (#1879)', () => {
  const goblin = (state: CombatantState) => combatant({ id: 'g', label: 'Goblin', state });

  it('keeps the state it told of a target that falls later', () => {
    const state = new CombatState();
    state.apply(encounter({ combatants: [goblin(CombatantState.UNHURT)] }));
    const s = {
      data: { state },
      done: signal(true),
      cast: signal({}),
    } as unknown as CastState;
    const texts = new CastTexts(
      s,
      {} as CastChoices,
      {} as CastArea,
      { pendings: signal(new Map()) } as unknown as CastDamage,
    );
    expect(texts.labels().get('g')?.state).toBe(CombatantState.UNHURT);

    state.apply(encounter({ revision: 9, combatants: [goblin(CombatantState.DEFEATED)] }));

    expect(texts.labels().get('g')?.state).toBe(CombatantState.UNHURT);
  });
});
