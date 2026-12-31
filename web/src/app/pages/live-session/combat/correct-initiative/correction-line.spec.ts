// The words of the dialog "Corrigir a iniciativa" (#1668): one row for each line of the drawing.
import {
  type Combatant,
  CombatantKind,
  InitiativeCorrection_Change as Change,
  InitiativeCorrection_Reason as Reason,
  InitiativeCorrectionSchema,
} from '../../../../../gen/meurpg/play/v1/combat_pb';
import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { combatant } from '../../../../core/combat/combat-testing';
import { correctionLine, correctionTitle } from './correction-line';

const player = (id: string, label: string, over: object = {}) =>
  combatant({ id, label, kind: CombatantKind.PLAYER, ...over });
const toren = player('t', 'Toren');
const folha = player('f', 'Folha');
const pensantus = player('p', 'Pensantus');
const brisa = player('b', 'Brisa');
const g1 = combatant({ id: 'g1', label: 'Goblin 1' });
const g2 = combatant({ id: 'g2', label: 'Goblin 2' });
const wolves = [1, 2, 3].map((n) =>
  combatant({ id: `w${n}`, label: `Lobo Sombrio ${n}`, summonGroupId: 's' }),
);
const all: readonly Combatant[] = [folha, g1, brisa, pensantus, g2, toren, ...wolves];

type Answer = MessageInitShape<typeof InitiativeCorrectionSchema>;
const said = (c: Combatant, total: number, a: Answer) => {
  const answer = create(InitiativeCorrectionSchema, {
    change: Change.CORRECTS,
    together: 1,
    ...a,
  } as never);
  const l = correctionLine(c, total, answer, all);
  return `${l.icon}|${l.when}|${l.where}`;
};

describe('the line of a correction', () => {
  it.each<[string, Combatant, number, Answer, string]>([
    [
      'at once',
      toren,
      13,
      { afterId: 'p', beforeId: 'g2' },
      'check_circle|Vale agora.|Toren fica entre Pensantus e o Goblin 2.',
    ],
    [
      'at once, already acted',
      folha,
      17,
      { afterId: 'g1', beforeId: 'b', acted: true },
      'check_circle|Vale agora.|Folha fica entre o Goblin 1 e Brisa. Folha já agiu nesta rodada.',
    ],
    [
      'next round, place passed',
      toren,
      19,
      { fromRound: 3, afterId: 'f', beforeId: 'g1', reason: Reason.PLACE_PASSED },
      'schedule|Vale a partir da rodada 3.|Toren fica entre Folha e o Goblin 1. Esse lugar já passou.',
    ],
    [
      'next round, acted',
      folha,
      11,
      { fromRound: 3, afterId: 'g2', beforeId: 't', reason: Reason.ACTED, acted: true },
      'schedule|Vale a partir da rodada 3.|Folha fica entre o Goblin 2 e Toren. Folha já agiu nesta rodada.',
    ],
    [
      'next round, on turn',
      pensantus,
      17,
      { fromRound: 3, afterId: 'g1', beforeId: 'b', reason: Reason.ON_TURN },
      'schedule|Vale a partir da rodada 3.|Pensantus fica entre o Goblin 1 e Brisa. Agora é a vez de Pensantus.',
    ],
    [
      'the same total as another',
      toren,
      16,
      { fromRound: 3, afterId: 'b', sharesIds: ['b'], reason: Reason.PLACE_PASSED },
      'link|Vale a partir da rodada 3.|Toren e Brisa agem no mesmo turno.',
    ],
    [
      'the creatures of one casting',
      wolves[0],
      13,
      { together: 3, afterId: 'p', beforeId: 'g2' },
      'check_circle|Vale agora.|Os 3 Lobos Sombrios dividem uma rolagem e mudam juntos: ficam entre Pensantus e o Goblin 2.',
    ],
    [
      'first',
      toren,
      25,
      { beforeId: 'f' },
      'check_circle|Vale agora.|Toren fica em primeiro, antes de Folha.',
    ],
    [
      'last',
      toren,
      1,
      { afterId: 'g2' },
      'check_circle|Vale agora.|Toren fica por último, depois do Goblin 2.',
    ],
    [
      'the same number',
      toren,
      9,
      { change: Change.SAME },
      'edit|Toren já tem 9.|Digite o total certo.',
    ],
    [
      'the number that waits, with the round of the correction that waits',
      player('t', 'Toren', { initiativeNext: 19, initiativeNextRound: 3 }),
      19,
      { change: Change.SAME_AS_WAITING },
      'edit|19 já espera a rodada 3.|Digite o total certo.',
    ],
    [
      'taking it back',
      player('t', 'Toren', { initiativeNext: 19, initiativeNextRound: 3 }),
      9,
      { change: Change.TAKES_BACK },
      'undo|Volta a valer 9.|A correção para 19 sai.',
    ],
  ])('%s', (_name, c, total, answer, words) => {
    expect(said(c, total, answer)).toBe(words);
  });

  it('agrees with feminine creatures of one casting', () => {
    const snakes = [1, 2].map((n) =>
      combatant({ id: `c${n}`, label: `Cobra ${n}`, summonGroupId: 'c' }),
    );
    expect(said(snakes[0], 13, { together: 2 })).toBe(
      'check_circle|Vale agora.|As 2 Cobras dividem uma rolagem e mudam juntas.',
    );
  });

  it('titles a player, a creature and the creatures of one casting', () => {
    expect(correctionTitle(toren, all)).toBe('Corrigir a iniciativa de Toren');
    expect(correctionTitle(g1, all)).toBe('Corrigir a iniciativa do Goblin 1');
    expect(correctionTitle(wolves[1], all)).toBe('Corrigir a iniciativa dos Lobos Sombrios');
  });
});
