import { create } from '@bufbuild/protobuf';

import { CombatantKind, CombatantSide } from '../../../../gen/meurpg/play/v1/combat_pb';
import { TurnOptionsSchema } from '../../../../gen/meurpg/rules/v1/rules_pb';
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

  it('keeps the turn, its options and the offer form while a member falls and comes back', async () => {
    const at = (revision: number, group: string[], defeated: boolean) =>
      encounter({
        revision,
        currentCombatantId: 'g',
        turnGroupIds: group,
        combatants: [
          combatant({ id: 'g', label: 'Goblin 1' }),
          combatant({ id: 'h', label: 'Goblin 2', defeated }),
        ],
      });
    let reads = 0;
    const empty = {
      options: create(TurnOptionsSchema, {}),
      attackTargets: [],
      spellTargets: [],
      pendingDamages: [],
      resourceTargets: [],
    };
    const m = mountCombatView({
      master: true,
      enc: at(1, ['g', 'h'], false),
      api: {
        // Only the first read answers: what is on screen later was kept, not read again.
        turnOptions: () => (reads++ === 0 ? Promise.resolve(empty) : new Promise(() => undefined)),
      },
    });
    await settle(m.fixture, 2);
    const view = m.fixture.componentInstance as unknown as {
      turnKey: () => string;
      turn: { data: () => unknown };
      offers: { offering: { (): boolean; set: (open: boolean) => void } };
    };
    const first = view.turnKey();
    view.offers.offering.set(true);
    for (const next of [at(2, ['g'], true), at(3, ['g', 'h'], false)]) {
      m.state.apply(next);
      await settle(m.fixture, 2);
      expect(view.turnKey()).toBe(first);
      expect(view.offers.offering()).toBe(true);
      expect(view.turn.data()).not.toBeNull();
    }
  });
});
