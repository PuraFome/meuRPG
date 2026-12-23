import { create } from '@bufbuild/protobuf';

import {
  EffectMenuTypeSchema,
  GetEffectMenuResponseSchema,
  TableEffectSchema,
} from '../../../gen/meurpg/rules/v1/table_content_pb';
import { EffectMenuVm, draftToEffect, effectToDraft } from './effect-draft';

/** The real menu's fields of the types that have a carried one. */
const menu = new EffectMenuVm(
  create(GetEffectMenuResponseSchema, {
    types: [
      ['extra_damage', ['value', 'line']],
      ['weapon_rule', ['weapon', 'line']],
      ['pseudo_weapon', ['weapon', 'range_ft', 'long_range_ft']],
    ].map(([type, names]) =>
      create(EffectMenuTypeSchema, {
        type: type as string,
        fields: (names as string[]).map((name) => ({ name, kind: 'text' })),
      }),
    ),
  }),
);

/** `line` and `long_range_ft` have no input on the screen: opening and saving an effect keeps them. */
describe('the fields the editor carries without drawing them', () => {
  const reopen = (stored: object) =>
    draftToEffect(effectToDraft(create(TableEffectSchema, stored)), menu);

  it('keeps the line of an extra_damage', () => {
    const e = reopen({ type: 'extra_damage', value: '2', line: 'Lançador de Faíscas' });
    expect(e.line).toBe('Lançador de Faíscas');
  });

  it('keeps the line of a weapon_rule', () => {
    const e = reopen({ type: 'weapon_rule', weapon: 'any', line: 'equipment:dagger' });
    expect(e.line).toBe('equipment:dagger');
  });

  it('keeps the long range of a pseudo_weapon, and leaves it out of a melee one', () => {
    const stored = { type: 'pseudo_weapon', rangeFt: 30, longRangeFt: 60 };
    expect(reopen({ ...stored, weapon: 'ranged' }).longRangeFt).toBe(60);
    expect(reopen({ ...stored, weapon: 'melee' })).not.toHaveProperty('longRangeFt');
  });
});
