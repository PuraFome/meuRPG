import { CombatantKind, type Encounter } from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from './combat-testing';
import { TurnLeft } from './turn-left';

const brisa = combatant({
  id: 'brisa',
  label: 'Brisa',
  kind: CombatantKind.PLAYER,
  initiative: 18,
});
const pen = combatant({
  id: 'pen',
  label: 'Pensantus',
  kind: CombatantKind.PLAYER,
  mine: true,
  initiative: 12,
});
const goblin = combatant({ id: 'g', label: 'Goblin 1' });
const g1 = combatant({ id: 'g1', label: 'Goblin 1' });
const g2 = combatant({ id: 'g2', label: 'Goblin 2' });

function at(current: string, round = 2, over: Partial<Encounter> = {}): Encounter {
  return encounter({
    round,
    currentCombatantId: current,
    combatants: [brisa, pen, goblin],
    ...over,
  });
}

function follow(...turns: Encounter[]) {
  const t = new TurnLeft();
  turns.forEach((e) => t.follow(e));
  return t.line();
}

describe('TurnLeft', () => {
  it('says who got the turn back', () => {
    expect(follow(at('pen'), at('brisa'))).toEqual({
      lead: 'O mestre devolveu a vez para Brisa.',
      rest: 'A sua vem em seguida.',
    });
  });

  it('says nothing of a turn that was ended, with two combatants too', () => {
    expect(follow(at('pen'), at('g'))).toBeNull();
    const two = (id: string, round: number) => at(id, round, { combatants: [brisa, pen] });
    expect(follow(two('pen', 2), two('brisa', 3))).toBeNull();
  });

  it('says a turn of the master only when the round went down', () => {
    const master = (round: number) => at('', round, { masterTurn: true });
    expect(follow(at('pen'), master(1))?.lead).toBe('A vez voltou para o mestre.');
    expect(follow(at('pen'), master(2))).toBeNull();
  });

  it('names a creature with its article', () => {
    const first = (id: string) => at(id, 2, { combatants: [goblin, pen] });
    expect(follow(first('pen'), first('g'))?.lead).toBe('O mestre devolveu a vez para o Goblin 1.');
  });

  it('keeps the sentence while the same turn is read again, and drops it when the turn passes', () => {
    expect(follow(at('pen'), at('brisa'), at('brisa'))).not.toBeNull();
    expect(follow(at('pen'), at('brisa'), at('pen'))).toBeNull();
    expect(follow(at('pen'), at('brisa'), at('g'))).toBeNull();
  });

  it('keeps the sentence while the same turn of the master is read again', () => {
    const master = () => at('', 1, { masterTurn: true });
    expect(follow(at('pen'), master(), master())?.lead).toBe('A vez voltou para o mestre.');
  });

  it('keeps the sentence of a group of NPCs, and names them together', () => {
    const group = () => at('', 2, { turnGroupIds: ['g1', 'g2'], combatants: [g1, g2, pen] });
    const start = at('pen', 2, { combatants: [g1, g2, pen] });
    expect(follow(start, group(), group())?.lead).toBe('O mestre devolveu a vez para os Goblins.');
  });
});
