import { signal } from '@angular/core';

import type { Combatant, GetTurnOptionsResponse } from '../../../../gen/meurpg/play/v1/combat_pb';
import { combatant } from '../../../core/combat/combat-testing';
import { liveOptionsOf, readingOptionsOf } from './combat-sheets-context';

describe('the options of the one a sheet is for', () => {
  it('stay the last read, as being read, once the turn went on to another', () => {
    const subject = signal<Combatant | null>(combatant({ id: 'w', label: 'Wight' }));
    const answer = {} as GetTurnOptionsResponse;
    const ctx = {
      own: () => null,
      subject,
      isMaster: () => true,
      options: () => (subject()?.id === 'w' ? answer : null),
      creatureOptions: () => new Map<string, GetTurnOptionsResponse>(),
      optionsSettling: () => false,
    };
    const options = liveOptionsOf(ctx, 'w', false);
    const reading = readingOptionsOf(ctx, 'w', false);
    expect([options(), reading()]).toEqual([answer, '']);

    subject.set(combatant({ id: 'z', label: 'Zumbi 1' }));
    expect([options(), reading()]).toEqual([answer, 'A vez passou. Feche a folha e abra de novo.']);
  });

  it('are read by the creature’s own flag for a creature’s sheet, whoever is on turn', () => {
    const settling = signal(true);
    const ctx = {
      own: () => null,
      subject: () => null,
      isMaster: () => false,
      options: () => null,
      creatureOptions: () => new Map<string, GetTurnOptionsResponse>(),
      optionsSettling: (creature: boolean) => creature && settling(),
    };
    const reading = readingOptionsOf(ctx, 'w', true);
    expect(reading()).toBe('Lendo as suas opções…');
    settling.set(false);
    expect(reading()).toBe('');
  });
});
