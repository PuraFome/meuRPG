import { create } from '@bufbuild/protobuf';

import {
  EffectMenuTypeSchema,
  GetEffectMenuResponseSchema,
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
        fields: ['forced_move', 'forced_move_ft', 'frequency', 'line', 'text_pt'].map((name) => ({
          name,
          kind: 'text',
        })),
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

  it('is not offered as a new effect', () => {
    expect(menu.typesFor(false).map((t) => t.type)).toEqual(['note']);
  });
});
