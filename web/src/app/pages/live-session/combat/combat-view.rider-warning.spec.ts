import { create } from '@bufbuild/protobuf';

import { HitRiderChoice, HitRiderOfferSchema } from '../../../../gen/meurpg/play/v1/combat_pb';
import { MasterRule } from '../../../../gen/meurpg/play/v1/rule_warning_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { answerWarnings, warningError } from '../../../shared/rule-warning/rule-warning-testing';
import { mountCombatView } from './combat-view-testing';

// "Aplicar" of a creature's grapple (#1476) goes through the master's warning.

const fight = () =>
  encounter({
    combatants: [
      combatant({ id: 'croc', label: 'Crocodilo' }),
      combatant({ id: 'ogre', label: 'Ogro' }),
    ],
    hitRiders: [
      create(HitRiderOfferSchema, {
        id: 'r1',
        attackerId: 'croc',
        targetId: 'ogre',
        actionNamePt: 'Mordida',
      }),
    ],
  });

const tooBig = () =>
  warningError(
    [MasterRule.ATTACK_GRAPPLE_SIZE],
    [{ rule: MasterRule.ATTACK_GRAPPLE_SIZE, targetId: 'ogre', maxSize: 'Medium' }],
  );

function mount() {
  let asked = 0;
  return mountCombatView({
    enc: fight(),
    master: true,
    api: {
      useHitRider: () => {
        if (asked++ === 0) {
          throw tooBig();
        }
        return fight();
      },
    },
  });
}

describe('CombatView: "Aplicar" of a grapple on a creature too big for it', () => {
  const pick = { id: 'r1', choice: HitRiderChoice.APPLY };
  const applied = ['c', 'enc', 'r1', HitRiderChoice.APPLY];

  it('asks the master, and sends the rule once confirmed', async () => {
    const { view, callsOf } = mount();
    const { opened } = answerWarnings(true);
    expect(await view.answerRider(pick)).toBe(true);
    expect(opened).toHaveLength(1);
    expect(opened[0].subtitle).toBe('Crocodilo · Mordida');
    expect(opened[0].rows[0].lines).toEqual([{ left: 'Ogro', right: 'só até Médio' }]);
    expect(callsOf('useHitRider').map((c) => c.args)).toEqual([
      applied,
      [...applied, undefined, [MasterRule.ATTACK_GRAPPLE_SIZE]],
    ]);
  });

  it('sends nothing more on "Cancelar", with no error', async () => {
    const { view, callsOf } = mount();
    answerWarnings(false);
    expect(await view.answerRider(pick)).toBe(false);
    expect(callsOf('useHitRider').map((c) => c.args)).toEqual([applied]);
    expect(view.error()).toBe('');
  });
});
