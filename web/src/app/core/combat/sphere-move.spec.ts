import { create } from '@bufbuild/protobuf';

import {
  CombatantKind,
  CombatantSide,
  PreviewSpellZoneMoveResponseSchema,
} from '../../../gen/meurpg/play/v1/combat_pb';
import { combatant, spellZone } from './combat-testing';
import { movesAsSphere, type SphereMoveInput, sphereListSpec, sphereMoveView } from './sphere-move';

const plain = (t: string | undefined) => (t ?? '').replace(/\u00a0/g, ' ');

const zone = spellZone({
  id: 'z',
  spellKey: 'spell:flaming-sphere',
  spellNamePt: 'Esfera Flamejante',
  ownerCombatantId: 'brisa',
  origin: { col: 4, row: 4 },
  moveRangeFt: 30,
  saveAbility: 'DEX',
  saveAbilityNamePt: 'Destreza',
});

const combatants = [
  combatant({ id: 'brisa', label: 'Brisa', kind: CombatantKind.PLAYER }),
  combatant({ id: 'bento', label: 'Bento', kind: CombatantKind.PLAYER }),
  combatant({ id: 'g2', label: 'Goblin 2', kind: CombatantKind.NPC, side: CombatantSide.ENEMY }),
];

const answer = (over: {
  origin?: { col: number; row: number };
  rammedId?: string;
  stoppedByWall?: boolean;
  missingFt?: number;
}) =>
  create(PreviewSpellZoneMoveResponseSchema, {
    origin: { col: 8, row: 4 },
    ...over,
  });

const view = (over: Partial<SphereMoveInput> = {}) =>
  sphereMoveView({
    zone,
    picked: { col: 8, row: 4 },
    answer: answer({}),
    combatants,
    rangeFt: 30,
    warnsBeyond: false,
    ...over,
  });

const words = (v: ReturnType<typeof view>) => [v.strong, ...v.lines].map(plain);

describe('what the move sheet of the sphere says', () => {
  it('is the sphere by its spell', () => {
    expect(movesAsSphere(zone)).toBe(true);
    expect(movesAsSphere(spellZone({ id: 'm' }))).toBe(false);
    expect(movesAsSphere(null)).toBe(false);
  });

  it('gives the distance, the range and the near sentence of a free square', () => {
    const v = view();
    expect(words(v)).toEqual([
      '6 m · 4 quadrados',
      'Dentro do alcance, até 9 m.',
      'Quem terminar o turno a até 1,5 m da esfera faz o teste.',
    ]);
    expect(v.ready).toBe(true);
    expect(v.rammed).toBe(false);
    expect(v.warning).toBeNull();
  });

  it('says nothing and is off with nothing picked, with no answer, or on the square it is on', () => {
    for (const v of [
      view({ picked: null, answer: null }),
      view({ answer: null }),
      view({ picked: { col: 4, row: 4 }, answer: answer({ origin: { col: 4, row: 4 } }) }),
    ]) {
      expect(v.strong).toBe('');
      expect(v.lines).toEqual([]);
      expect(v.ready).toBe(false);
    }
  });

  it('says where a wall stops it, in the place of the range', () => {
    const v = view({
      picked: { col: 10, row: 4 },
      answer: answer({ origin: { col: 7, row: 4 }, stoppedByWall: true }),
    });
    expect(words(v)).toEqual([
      '4,5 m · 3 quadrados',
      'Há uma parede no caminho: a esfera para a 4,5 m.',
      'Quem terminar o turno a até 1,5 m da esfera faz o teste.',
    ]);
    expect(v.ready).toBe(true);
  });

  it('says whom it hits and the save asked now, with no warning for an enemy', () => {
    const v = view({ answer: answer({ origin: { col: 7, row: 4 }, rammedId: 'g2' }) });
    expect(words(v)).toEqual([
      'A esfera bate em Goblin 2 e para ao lado.',
      'Goblin 2 faz o teste de Destreza agora.',
    ]);
    expect(v.rammed).toBe(true);
    expect(v.ready).toBe(true);
    expect(v.warning).toBeNull();
  });

  it('may hit without moving', () => {
    const v = view({ answer: answer({ origin: { col: 4, row: 4 }, rammedId: 'g2' }) });
    expect(v.ready).toBe(true);
  });

  it('warns about an ally, and never about the caster itself', () => {
    const bento = view({ answer: answer({ rammedId: 'bento' }) });
    expect(bento.warning).toEqual({
      strong: 'Bento está nesse espaço.',
      rest: 'A esfera atinge aliados também. Escolha outro espaço se não for isso.',
    });
    expect(bento.ready).toBe(true);
    expect(view({ answer: answer({ rammedId: 'brisa' }) }).warning).toBeNull();
  });

  it('has no range line for the master, and takes a square past it for the one acting for the caster', () => {
    const master = view({ rangeFt: 0 });
    expect(words(master)).toEqual([
      '6 m · 4 quadrados',
      'Quem terminar o turno a até 1,5 m da esfera faz o teste.',
    ]);
    const far = view({
      picked: { col: 14, row: 4 },
      answer: answer({ origin: { col: 14, row: 4 }, missingFt: 20 }),
      warnsBeyond: true,
    });
    expect(far.refusal).toBe('');
    expect(far.ready).toBe(true);
    expect(words(far)).toHaveLength(2);
  });

  it('takes the server for a player past the range', () => {
    const v = view({ answer: answer({ missingFt: 5 }) });
    expect(plain(v.refusal)).toBe(
      'Longe demais: a esfera anda até 9 m do ponto atual. Faltam 1,5 m.',
    );
    expect(v.strong).toBe('');
    expect(v.ready).toBe(false);
  });
});

describe('the list of the sphere without a map', () => {
  const spec = sphereListSpec('Destreza');

  it('asks for one, with nobody first', () => {
    expect(spec.pick).toBe('one');
    expect(spec.caption).toBe('A esfera bate em alguém? Escolha um.');
    expect(spec.none).toEqual({ label: 'Em ninguém', sub: 'A esfera só muda de lugar' });
    expect(spec.note).toBe('O mestre confere quem está perto da esfera.');
  });

  it('says what the move does and names the button by the pick', () => {
    expect(spec.status([])).toEqual({
      strong: '',
      rest: 'A esfera muda de lugar e não bate em ninguém.',
    });
    expect(spec.button([])).toBe('Mover a esfera');
    expect(spec.status(['Goblin 2'])).toEqual({
      strong: 'A esfera bate em Goblin 2 e para ao lado.',
      rest: 'Goblin 2 faz o teste de Destreza agora.',
    });
    expect(spec.button(['Goblin 2'])).toBe('Mover e bater');
  });
});
