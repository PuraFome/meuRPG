import {
  type CombatLogRound,
  CombatLogKind,
  CombatantKind,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { CommandWatch } from './commanded-watch';
import { combatant, encounter } from './combat-testing';

const brasa = (bonusActionUsed: boolean) =>
  combatant({
    id: 'b',
    label: 'Brasa',
    kind: CombatantKind.PLAYER,
    characterId: 'char-b',
    mine: true,
    controlledByMe: true,
    bonusActionUsed,
  });
const canhao = (over = {}) =>
  combatant({
    id: 'c',
    label: 'Canhão',
    kind: CombatantKind.CREATURE,
    ownerCharacterId: 'char-b',
    controlledByMe: true,
    actsOnOwnerBonus: true,
    hitPointsCurrent: 25,
    ...over,
  });
const now = (bonus: boolean, over = {}, current = 'b') =>
  encounter({ currentCombatantId: current, combatants: [brasa(bonus), canhao(over)] });
const log = (kind: CombatLogKind, actorId = 'c') =>
  [
    { round: now(true).round, entries: [{ id: 'e', kind, actorId }] },
  ] as unknown as CombatLogRound[];
const spent = { commanded: true, actionUsed: true };

describe('CommandWatch: the undo of an order', () => {
  it.each([
    [CombatLogKind.ATTACK, 'o ataque'],
    [CombatLogKind.MOVED, 'o movimento'],
    [CombatLogKind.SPELL_CAST, 'a ação'],
  ])('says what the master took back (%s)', (kind, words) => {
    const watch = new CommandWatch();
    watch.read(now(true, spent), log(kind));
    watch.read(now(false, { commanded: false }), []);
    expect(watch.undone().get('c')).toBe(
      `O mestre desfez ${words} do Canhão: a sua ação bônus voltou.`,
    );
  });

  it('says nothing when the turn passed, nor when the bonus action is still spent', () => {
    const watch = new CommandWatch();
    watch.read(now(true, spent), log(CombatLogKind.ATTACK));
    watch.read(now(false, {}, 'x'), []);
    expect(watch.undone().size).toBe(0);
    watch.read(now(true, spent), log(CombatLogKind.ATTACK));
    watch.read(now(true, { commanded: false }), []);
    expect(watch.undone().size).toBe(0);
  });

  it('takes the sentence away once it is commanded again', () => {
    const watch = new CommandWatch();
    watch.read(now(true, spent), log(CombatLogKind.ATTACK));
    watch.read(now(false), []);
    watch.read(now(true, spent), log(CombatLogKind.ATTACK));
    expect(watch.undone().size).toBe(0);
  });
});

describe('CommandWatch: a creature at 0 hit points', () => {
  const words = 'O Canhão chegou a 0 PV e saiu do combate.';

  it('tells it once, takes it away with an undo, and is not news on the first read', () => {
    const watch = new CommandWatch();
    watch.read(now(false, { defeated: true }), []);
    expect(watch.down()).toBe('');
    watch.read(now(false), []);
    watch.read(now(false, { defeated: true, hitPointsCurrent: 0 }), []);
    expect(watch.down()).toBe(words);
    watch.read(now(false), []);
    expect(watch.down()).toBe('');
  });

  it('tells it for one that left the list at 0, not for one dismissed with hit points', () => {
    const gone = encounter({ currentCombatantId: 'b', combatants: [brasa(false)] });
    const watch = new CommandWatch();
    watch.read(now(false, { hitPointsCurrent: 0 }), []);
    watch.read(gone, []);
    expect(watch.down()).toBe(words);
    watch.dismiss();
    expect(watch.down()).toBe('');
    watch.read(now(false), []);
    watch.read(gone, []);
    expect(watch.down()).toBe('');
  });

  it('starts over in another combat', () => {
    const watch = new CommandWatch();
    watch.read(now(false), []);
    watch.read(now(false, { defeated: true }), []);
    watch.read(encounter({ id: 'other', combatants: [] }), []);
    expect(watch.down()).toBe('');
  });
});
