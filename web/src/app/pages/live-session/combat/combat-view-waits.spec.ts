import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { CombatLogKind } from '../../../../gen/meurpg/play/v1/combat_pb';
import { CombatLogState } from '../../../core/combat/combat-log-state';
import type { CombatState } from '../../../core/combat/combat-state';
import { combatant, encounter } from '../../../core/combat/combat-testing';
import { followWaits } from './combat-view-waits';

/** The master's corrections of the player's hit points, as the fight's log tells them (#1920). */
describe('followWaits: the correction of the hit points', () => {
  const me = combatant({ id: 'me', label: 'Pensantus', mine: true });
  const entry = (id: string, targetId = 'me', kind = CombatLogKind.HIT_POINTS_ADJUSTED) =>
    ({ id, targetId, kind }) as never;

  function setup(master = false) {
    const corrected = signal('');
    const log = TestBed.runInInjectionContext(() => new CombatLogState());
    const fight = signal(encounter({ id: 'e1', combatants: [me] }));
    TestBed.runInInjectionContext(() =>
      followWaits({
        isMaster: () => master,
        encounter: fight,
        own: signal(me),
        contests: signal([]),
        log,
        state: () => ({ asked: signal(null), corrected }) as unknown as CombatState,
      }),
    );
    const read = (...entries: never[]) => {
      log.rounds.set([{ entries } as never]);
      log.loaded.set(true);
      TestBed.tick();
    };
    return { corrected, fight, read };
  }

  it('takes a correction that is new since the log was first read', () => {
    const { corrected, read } = setup();
    read(entry('a'));
    expect(corrected()).toBe('');
    read(entry('a'), entry('b'));
    expect(corrected()).toBe('b');
  });

  it("is not another character's line, nor another kind of line", () => {
    const { corrected, read } = setup();
    read();
    read(entry('a', 'other'), entry('b', 'me', CombatLogKind.UNSPECIFIED));
    expect(corrected()).toBe('');
  });

  it('is no news on the first read of another fight', () => {
    const { corrected, fight, read } = setup();
    read();
    fight.set(encounter({ id: 'e2', combatants: [me] }));
    read(entry('old'));
    expect(corrected()).toBe('');
  });

  it('says nothing to the master', () => {
    const { corrected, read } = setup(true);
    read();
    read(entry('a'));
    expect(corrected()).toBe('');
  });
});
