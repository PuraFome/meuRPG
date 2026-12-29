import { CombatantKind, CombatantSide } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { settle } from '../../../../test-settle';
import { mountCombatView } from './combat-view-testing';

// What waits for the turn's options ("Encerrar a minha parte") belongs to a turn: the joint turn is one.

const player = (id: string, label: string) =>
  combatant({ id, label, kind: CombatantKind.PLAYER, side: CombatantSide.PARTY });

describe('CombatView: the key of the turn on screen', () => {
  it('stays when a part of a joint turn ends, and changes with the next turn', async () => {
    const at = (revision: number, current: string, group: string[]) =>
      encounter({
        revision,
        currentCombatantId: current,
        turnGroupIds: group,
        combatants: [
          player('a', 'Brisa'),
          player('b', 'Toren'),
          combatant({ id: 'g', label: 'Goblin' }),
        ],
      });
    const m = mountCombatView({ enc: at(1, 'a', ['a', 'b']) });
    await settle(m.fixture, 2);
    const view = m.fixture.componentInstance as unknown as { turnKey: () => string };
    const first = view.turnKey();
    m.state.apply(at(2, 'b', ['a', 'b']));
    await settle(m.fixture, 2);
    expect(view.turnKey()).toBe(first);
    m.state.apply(at(3, 'g', ['g']));
    await settle(m.fixture, 2);
    expect(view.turnKey()).not.toBe(first);
  });
});
