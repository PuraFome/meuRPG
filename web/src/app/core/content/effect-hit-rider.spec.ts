import { create } from '@bufbuild/protobuf';

import {
  EffectMenuTypeSchema,
  GetEffectMenuResponseSchema,
  TableEffectModifierKind,
  TableEffectSchema,
} from '../../../gen/meurpg/rules/v1/table_content_pb';
import { EffectMenuVm, draftToEffect, effectToDraft } from './effect-draft';
import { keptView } from './effect-kept';

const menu = new EffectMenuVm(
  create(GetEffectMenuResponseSchema, {
    types: [
      create(EffectMenuTypeSchema, { type: 'note', namePt: 'Nota' }),
      create(EffectMenuTypeSchema, {
        type: 'hit_rider',
        namePt: 'Empurrar ou puxar ao acertar',
        fields: [
          'forced_move',
          'forced_move_ft',
          'hit_effect',
          'lasts',
          'duration_rounds',
          'frequency',
          'line',
          'text_pt',
        ].map((name) => ({ name, kind: 'text' })),
      }),
    ],
  }),
);

/** The editor has no input for a `hit_rider`: opening and saving keeps it whole, read-only. */
describe('a hit_rider in the editor', () => {
  const stored = {
    type: 'hit_rider',
    line: 'spell:eldritch-blast',
    forcedMove: 'pull',
    forcedMoveFt: 15,
    frequency: 'each_hit',
    saveAbility: 'str',
    ability: 'int',
    while: 'postura',
    textPt: 'Puxa.',
  };
  const draft = () => effectToDraft(create(TableEffectSchema, stored));

  it('is sent back as it was stored', () => {
    expect(draftToEffect(draft(), menu)).toEqual(stored);
  });

  it('is shown read-only, with its distance in metres', () => {
    const view = keptView(draft(), menu);
    expect(view?.rows).toContainEqual(['Movimento', 'puxar 4,5 m']);
  });

  it('names the spell or weapon of its line, and shows the key only without a name', () => {
    const names = {
      nameOf: (key: string) => (key === 'spell:eldritch-blast' ? 'Rajada Mística' : key),
    };
    expect(keptView(draft(), menu, names)?.rows).toContainEqual(['Ataque', 'Rajada Mística']);
    const other = effectToDraft(
      create(TableEffectSchema, { ...stored, line: 'weapon:sumida@mesa' }),
    );
    expect(keptView(other, menu, names)?.rows).toContainEqual(['Ataque', 'weapon:sumida@mesa']);
  });

  it('is not offered as a new effect', () => {
    expect(menu.typesFor(false).map((t) => t.type)).toEqual(['note']);
  });
});

describe('a hit_rider that leaves an effect', () => {
  const stored = {
    type: 'hit_rider',
    hitEffect: {
      conditions: ['condition:prone'],
      modifiers: [{ kind: TableEffectModifierKind.ATTACK_DISADVANTAGE, exceptSource: true }],
      playerLabelPt: 'Frio nos Ossos',
    },
    lasts: 'start_of_holder_turn',
  };
  const draft = () => effectToDraft(create(TableEffectSchema, stored));

  it('is sent back with its effect, end and spared source', () => {
    const sent = create(TableEffectSchema, draftToEffect(draft(), menu));
    expect(sent).toEqual(create(TableEffectSchema, stored));
  });

  it('is shown read-only with what it does and how long, and no movement', () => {
    const rows = keptView(draft(), menu)?.rows;
    expect(rows).toContainEqual(['Duração', 'até o começo do seu próximo turno']);
    expect(rows).toContainEqual([
      'Efeito no alvo',
      'condition:prone, desvantagem nos ataques contra qualquer um que não seja você',
    ]);
    expect(rows?.map(([label]) => label)).not.toContain('Movimento');
  });

  it('counts its rounds', () => {
    const rounds = effectToDraft(
      create(TableEffectSchema, { ...stored, lasts: '', durationRounds: '2' }),
    );
    expect(keptView(rounds, menu)?.rows).toContainEqual(['Duração', '2 rodadas']);
  });

  it('names each modifier, the slow one in metres', () => {
    const slow = effectToDraft(
      create(TableEffectSchema, {
        ...stored,
        hitEffect: {
          modifiers: [
            { kind: TableEffectModifierKind.SPEED_ADD, value: -10 },
            { kind: TableEffectModifierKind.AC_BONUS, value: 1 },
            {
              kind: TableEffectModifierKind.SAVE_DISADVANTAGE,
              abilities: ['str'],
            },
          ],
        },
      }),
    );
    expect(keptView(slow, menu)?.rows).toContainEqual([
      'Efeito no alvo',
      'deslocamento −3 m, CA +1, desvantagem em resistências (FOR)',
    ]);
    expect(draftToEffect(slow, menu)).toEqual(
      expect.objectContaining({ hitEffect: expect.anything() }),
    );
    expect(create(TableEffectSchema, draftToEffect(slow, menu)).hitEffect?.modifiers[0].value).toBe(
      -10,
    );
  });

  it('shows who reads the effect and the name the players see', () => {
    const rows = keptView(draft(), menu)?.rows;
    expect(rows).toContainEqual(['Quem vê o efeito', 'quem o carrega e o mestre']);
    expect(rows).toContainEqual(['Nome para os jogadores', 'Frio nos Ossos']);
  });
});
