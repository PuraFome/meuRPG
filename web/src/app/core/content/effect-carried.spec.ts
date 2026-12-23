import { create } from '@bufbuild/protobuf';

import { TableEffectSchema } from '../../../gen/meurpg/rules/v1/table_content_pb';
import { extraDamageMenu } from './content-testing-menu-damage';
import { stateMenu } from './content-testing-states';
import { draftToEffect, effectToDraft } from './effect-draft';

/** `line`, `long_range_ft` and a natural attack's `range_ft` have no input on the screen: opening and saving an effect keeps them. */
describe('the fields the editor carries without drawing them', () => {
  const reopen = (stored: object, m = stateMenu()) =>
    draftToEffect(effectToDraft(create(TableEffectSchema, stored)), m);

  it('keeps the line of an extra_damage', () => {
    const e = reopen(
      { type: 'extra_damage', applies: 'any_target', value: '2', line: 'Lançador de Faíscas' },
      extraDamageMenu(),
    );
    expect(e.line).toBe('Lançador de Faíscas');
  });

  it('keeps the line of a weapon_rule', () => {
    const e = reopen({ type: 'weapon_rule', weapon: 'any', line: 'equipment:dagger' });
    expect(e.line).toBe('equipment:dagger');
  });

  it('keeps the long range of a pseudo_weapon', () => {
    const e = reopen({ type: 'pseudo_weapon', weapon: 'ranged', rangeFt: 30, longRangeFt: 60 });
    expect(e.longRangeFt).toBe(60);
  });

  it('keeps the range and the long range of a natural_attack', () => {
    const e = reopen({ type: 'natural_attack', rangeFt: 20, longRangeFt: 60 });
    expect(e.rangeFt).toBe(20);
    expect(e.longRangeFt).toBe(60);
  });
});
