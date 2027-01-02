import { CombatState } from './combat-state';
import { combatant, encounter } from './combat-testing';

// A turn that begins shared is read at once, also where the page has no total to compare (#1907).
describe('CombatState: a player and a shared turn of NPCs', () => {
  it('reads the fight when the told groups say the turn is shared', () => {
    const state = new CombatState();
    const e = encounter({
      revision: 1,
      currentCombatantId: 'a',
      combatants: ['a', 'g1', 'g2'].map((id) => combatant({ id, label: id, initiative: undefined })),
      sharedTurnGroups: [{ combatantIds: ['g1', 'g2'] }] as never,
    });
    state.apply(e);
    const turn = { encounterId: e.id, revision: 2, round: e.round, masterTurn: false };
    expect(state.applyTurn({ ...turn, currentCombatantId: 'g1' })).toBe(false);
  });
});
