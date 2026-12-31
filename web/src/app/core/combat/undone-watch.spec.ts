import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { CombatLogKind, CombatantKind } from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant, encounter } from './combat-testing';
import { damageIn, fakeLog, logEntry } from './undone-testing';
import { type WatchedRoll, watchUndoneRoll } from './undone-watch';

const goblin = combatant({ id: 'g', label: 'Goblin 1' });
const me = (over: object = {}) =>
  combatant({ id: 't', label: 'Toren', kind: CombatantKind.PLAYER, mine: true, ...over });

function watch(over: Partial<WatchedRoll> = {}) {
  let revision = 1;
  const e = signal(encounter({ combatants: [me(), goblin], revision }));
  const sent = signal(false);
  const { log, tell, loaded, rounds } = fakeLog();
  const undone = TestBed.runInInjectionContext(() =>
    watchUndoneRoll(log, () => e(), {
      encounterId: 'enc',
      actorId: 't',
      kind: CombatLogKind.ATTACK,
      key: 'attack:longsword',
      sent: () => sent(),
      resumed: false,
      ...over,
    }),
  );
  const step = () => TestBed.tick();
  /** A newer read of the combat: the server raises the revision with every change. */
  const fight = (self: object = {}, others = [goblin]) => {
    e.set(encounter({ combatants: [me(self), ...others], revision: ++revision }));
    step();
  };
  /** The roll goes out, and the log then has its entry with the action spent. */
  const roll = (entry = logEntry('new'), spent: object = { actionUsed: true }) => {
    tell(logEntry('old'));
    step();
    sent.set(true);
    step();
    fight(spent);
    tell(entry, logEntry('old'));
    step();
  };
  const read = (...entries: ReturnType<typeof logEntry>[]) => {
    tell(...entries);
    step();
  };
  return { undone, roll, read, fight, sent, loaded, rounds, step };
}

describe('watchUndoneRoll', () => {
  it('says the roll was undone, and that the action came back', () => {
    const w = watch();
    w.roll();
    w.fight();
    w.read(logEntry('old'));
    expect(w.undone()).toEqual({ kind: 'action', back: 'Sua ação voltou.' });
  });

  it('names the slot of a spell beside the action', () => {
    const w = watch({ kind: CombatLogKind.SPELL_CAST, key: 'spell:fireball' });
    const spell = {
      slot: { level: 3 },
      targets: [{ targetId: 'g' }],
    };
    w.roll(
      logEntry('new', {
        kind: CombatLogKind.SPELL_CAST,
        key: 'spell:fireball',
        targetId: '',
        spell,
      }),
    );
    w.fight();
    w.read(logEntry('old'));
    expect(w.undone()).toEqual({
      kind: 'action',
      back: 'Sua ação e o espaço de 3º nível voltaram.',
    });
  });

  it('says the attacks left of the action for the second of two', () => {
    const w = watch({ attacksLeft: 1, attacksPerAction: 2 });
    w.roll();
    w.fight();
    w.read(logEntry('old'));
    expect(w.undone()).toEqual({ kind: 'action', back: 'Você ainda tem 1 ataque desta ação.' });
  });

  it('says nothing when the master hid the target: the entry left, and nothing came back', () => {
    const w = watch();
    w.roll(logEntry('new'), {});
    w.fight({}, []);
    w.read(logEntry('old'));
    expect(w.undone()).toBeNull();
  });

  it('says nothing before the log is loaded', () => {
    const w = watch();
    w.roll();
    w.loaded.set(false);
    w.rounds.set([]);
    w.fight();
    expect(w.undone()).toBeNull();
  });

  describe('the log and the combat are two reads, in either order', () => {
    const extra = { attacksLeft: 1, attacksPerAction: 2 };

    it('waits for the combat when the log without the attack comes first', () => {
      const w = watch();
      w.roll();
      w.read(logEntry('old'));
      expect(w.undone()).toBeNull();
      w.fight();
      expect(w.undone()).toEqual({ kind: 'action', back: 'Sua ação voltou.' });
    });

    it('waits the same for the second attack of the action, where nothing comes back', () => {
      const w = watch(extra);
      w.roll();
      w.read(logEntry('old'));
      expect(w.undone()).toBeNull();
      w.fight({ actionUsed: true });
      expect(w.undone()).toEqual({ kind: 'action', back: 'Você ainda tem 1 ataque desta ação.' });
    });

    it('says the second attack was undone when the combat comes first', () => {
      const w = watch(extra);
      w.roll();
      w.fight({ actionUsed: true });
      expect(w.undone()).toBeNull();
      w.read(logEntry('old'));
      expect(w.undone()).toEqual({ kind: 'action', back: 'Você ainda tem 1 ataque desta ação.' });
    });

    it('says nothing of a hidden target when the log comes first, nor once the next turn frees the action', () => {
      const w = watch();
      w.roll();
      w.read(logEntry('old'));
      expect(w.undone()).toBeNull();
      w.fight({ actionUsed: true }, []);
      w.fight({}, []);
      expect(w.undone()).toBeNull();
    });

    it('says nothing of a hidden target when the combat comes first', () => {
      const w = watch();
      w.roll();
      w.fight({ actionUsed: true }, []);
      w.read(logEntry('old'));
      w.fight({}, []);
      expect(w.undone()).toBeNull();
    });
  });

  it('says the damage alone was undone when it waits for its roll again', () => {
    const w = watch();
    w.roll(logEntry('new', { damage: damageIn('APPLIED') }));
    w.read(logEntry('new', { damage: damageIn('AWAITING_ROLL') }), logEntry('old'));
    expect(w.undone()).toEqual({ kind: 'damage', n: 1 });
  });

  it('says nothing of a damage the master applied, or took back to rolled', () => {
    const w = watch();
    w.roll(logEntry('new', { damage: damageIn('ROLLED') }));
    w.read(logEntry('new', { damage: damageIn('APPLIED') }));
    w.read(logEntry('new', { damage: damageIn('ROLLED') }));
    expect(w.undone()).toBeNull();
  });

  it('follows the newest entry that waits for its damage in a sheet opened again', () => {
    const w = watch({ resumed: true });
    w.read(logEntry('new', { damage: damageIn('AWAITING_ROLL') }));
    w.read();
    w.fight();
    expect(w.undone()).toEqual({ kind: 'action', back: '' });
  });

  it('follows the hit that waits in a sheet opened again, never a newer miss', () => {
    const w = watch({ resumed: true });
    const hit = logEntry('hit', { damage: damageIn('AWAITING_ROLL') });
    w.read(logEntry('miss'), hit);
    w.fight({ actionUsed: true });
    w.read(hit);
    w.fight();
    expect(w.undone()).toBeNull();
    w.read();
    w.fight();
    expect(w.undone()).not.toBeNull();
  });

  it('follows the roll that appears once a held question is answered, in either order', () => {
    const w = watch({ heldOpen: true, sent: () => false });
    w.read(logEntry('old'));
    w.read(logEntry('new'), logEntry('old'));
    w.fight({ actionUsed: true });
    w.read(logEntry('old'));
    w.fight();
    expect(w.undone()).toEqual({ kind: 'action', back: 'Sua ação voltou.' });
  });
});
